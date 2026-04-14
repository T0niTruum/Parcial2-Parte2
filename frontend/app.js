const state = {
    vms: [],
    selectedVm: '',
    serviceName: '',
    isFetching: false
};

const dom = {
    vmSelect: document.getElementById('vmSelect'),
    serviceInput: document.getElementById('serviceInput'),
    consoleOutput: document.getElementById('consoleOutput'),
    loader: document.getElementById('loader'),
    statusBadge: document.getElementById('statusBadge'),
    toastContainer: document.getElementById('toastContainer'),
    logFilePath: document.getElementById('logFilePath'),
    btnWatchLog: document.getElementById('btnWatchLog'),
    logOutput: document.getElementById('logOutput'),
    buttons: {
        start: document.getElementById('btnStart'),
        stop: document.getElementById('btnStop'),
        restart: document.getElementById('btnRestart'),
        enable: document.getElementById('btnEnable'),
        disable: document.getElementById('btnDisable')
    }
};

let activeEventSource = null;

// Application Init
async function init() {
    try {
        const res = await fetch('/api/vms');
        state.vms = await res.json();
        
        dom.vmSelect.innerHTML = '<option value="" disabled selected>Selecciona una instancia...</option>';
        state.vms.forEach(vm => {
            const opt = document.createElement('option');
            opt.value = vm.alias;
            opt.textContent = `${vm.alias} (${vm.ip})`;
            dom.vmSelect.appendChild(opt);
        });

    } catch (e) {
        showToast('Error', 'No se pudo contactar al servidor base.', 'error');
    }
}

// Event Listeners
dom.vmSelect.addEventListener('change', (e) => {
    state.selectedVm = e.target.value;
    triggerStatusCheckIfReady();
});

dom.serviceInput.addEventListener('input', (e) => {
    state.serviceName = e.target.value.trim();
});

dom.serviceInput.addEventListener('blur', () => {
    triggerStatusCheckIfReady();
});

dom.serviceInput.addEventListener('keyup', (e) => {
    if (e.key === 'Enter') triggerStatusCheckIfReady();
});

function triggerStatusCheckIfReady() {
    if (state.selectedVm && state.serviceName) {
        fetchStatus();
    }
}

// Core API Calls
async function fetchStatus() {
    if (!state.selectedVm || !state.serviceName) {
        showToast('Atención', 'Selecciona una VM y un Servicio primero', 'warning');
        return;
    }

    setLoading(true);
    try {
        const res = await fetch(`/api/service/status?vm=${encodeURIComponent(state.selectedVm)}&service=${encodeURIComponent(state.serviceName)}`);
        const data = await res.json();

        if (!res.ok || data.status === 'error') {
            throw new Error(data.details || data.message || 'Error SSH');
        }

        renderConsole(data.output);
        parseAndApplyLogic(data.output);

    } catch (e) {
        renderConsole(`ERROR:\n${e.message}`);
        dom.statusBadge.textContent = 'ERROR';
        dom.statusBadge.className = 'px-3 py-1 text-xs font-bold uppercase rounded-full border hidden block bg-rose-500/20 text-rose-400 border-rose-500/50';
        showToast('Error de Status', e.message, 'error');
        disableAllButtons();
    } finally {
        setLoading(false);
    }
}

async function runAction(action) {
    if (!state.selectedVm || !state.serviceName) {
        showToast('Atención', 'Selecciona una VM y un Servicio primero', 'warning');
        return;
    }

    setLoading(true);
    dom.consoleOutput.textContent = `Ejecutando systemctl ${action} ${state.serviceName}...\n`;

    try {
        const res = await fetch('/api/service/action', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
                vm_alias: state.selectedVm,
                service_name: state.serviceName,
                action: action
            })
        });

        const data = await res.json();
        
        if (!res.ok || data.status === 'error') {
            throw new Error(data.details || data.message || 'Error al ejecutar comando');
        }

        showToast('Éxito', `Acción '${action}' lanzada correctamente.`, 'success');
        
        // Wait gracefully 1s before refreshing status to let the daemon settle
        setTimeout(() => fetchStatus(), 1000);

    } catch (e) {
        showToast(`Fallo en ${action}`, e.message, 'error');
        dom.consoleOutput.textContent += `\n>> Fallo: ${e.message}`;
    } finally {
        setLoading(false);
    }
}

// Live tail -f Log watcher implementation using EventSource
function toggleLogWatch() {
    if (activeEventSource) {
        // Stop watching
        activeEventSource.close();
        activeEventSource = null;
        dom.btnWatchLog.textContent = 'Iniciar Live';
        dom.btnWatchLog.classList.replace('bg-rose-600', 'bg-brand-600');
        dom.btnWatchLog.classList.replace('hover:bg-rose-500', 'hover:bg-brand-500');
        dom.logOutput.textContent += '\n\n[Conexión tail -f detenida manualmente]';
        return;
    }

    if (!state.selectedVm) {
        showToast('Atención', 'Selecciona una VM primero', 'warning');
        return;
    }

    const logPath = dom.logFilePath.value.trim();
    if (!logPath) {
        showToast('Atención', 'Ingresa la ruta absoluta del archivo de registro', 'warning');
        return;
    }

    dom.logOutput.textContent = `[Conectando tail -f para ${logPath}...]`;
    dom.btnWatchLog.textContent = 'Detener Live';
    dom.btnWatchLog.classList.replace('bg-brand-600', 'bg-rose-600');
    dom.btnWatchLog.classList.replace('hover:bg-brand-500', 'hover:bg-rose-500');

    const url = `/api/service/log?vm=${encodeURIComponent(state.selectedVm)}&file=${encodeURIComponent(logPath)}`;
    activeEventSource = new EventSource(url);

    activeEventSource.onopen = () => {
        dom.logOutput.textContent += '\n[Conexión establecida. Esperando nuevos registros...]\n\n';
    };

    activeEventSource.onmessage = (e) => {
        dom.logOutput.textContent += `${e.data}\n`;
        // Auto-scroll to bottom limit
        dom.logOutput.scrollTop = dom.logOutput.scrollHeight;
    };

    activeEventSource.onerror = (err) => {
        dom.logOutput.textContent += '\n[Se cerró prematuramente la conexión o hubo un error.]';
        activeEventSource.close();
        activeEventSource = null;
        dom.btnWatchLog.textContent = 'Iniciar Live';
        dom.btnWatchLog.classList.replace('bg-rose-600', 'bg-brand-600');
        dom.btnWatchLog.classList.replace('hover:bg-rose-500', 'hover:bg-brand-500');
    };
}

// Business Logic applying 
function parseAndApplyLogic(output) {
    if (!output) {
        dom.statusBadge.textContent = 'NOT FOUND';
        dom.statusBadge.className = 'px-3 py-1 text-xs font-bold uppercase rounded-full border hidden block bg-slate-500/20 text-slate-400 border-slate-500/50';
        enableAllButtons();
        return;
    }

    const isActive = output.includes('Active: active (running)');
    const isFailed = output.includes('Active: failed');
    const isInactive = output.includes('Active: inactive (dead)');
    const isEnabled = output.includes('; enabled;');
    const isDisabled = output.includes('; disabled;');

    // Reset button states
    enableAllButtons();

    // Semantic badge
    dom.statusBadge.classList.remove('hidden');
    if (isActive) {
        dom.statusBadge.textContent = 'RUNNING';
        dom.statusBadge.className = 'px-3 py-1 text-xs font-bold uppercase rounded-full border block bg-emerald-500/20 text-emerald-400 border-emerald-500/50';
        
        // Mutate buttons
        dom.buttons.start.disabled = true;
    } else if (isInactive || isFailed) {
        dom.statusBadge.textContent = isFailed ? 'FAILED' : 'STOPPED';
        dom.statusBadge.className = `px-3 py-1 text-xs font-bold uppercase rounded-full border block ${isFailed ? 'bg-rose-500/20 text-rose-400 border-rose-500/50' : 'bg-orange-500/20 text-orange-400 border-orange-500/50'}`;
        
        // Mutate buttons
        dom.buttons.stop.disabled = true;
    } else {
        dom.statusBadge.textContent = 'UNKNOWN';
        dom.statusBadge.className = 'px-3 py-1 text-xs font-bold uppercase rounded-full border block bg-blue-500/20 text-blue-400 border-blue-500/50';
    }

    if (isEnabled) {
        dom.buttons.enable.disabled = true;
    }
    if (isDisabled) {
        dom.buttons.disable.disabled = true;
    }
}

// Visual Helpers
function renderConsole(text) {
    dom.consoleOutput.textContent = text || 'Sin salida obtenida.';
}

function setLoading(isLoading) {
    state.isFetching = isLoading;
    if (isLoading) {
        dom.loader.style.opacity = '1';
        dom.loader.style.pointerEvents = 'auto';
        disableAllButtons();
    } else {
        dom.loader.style.opacity = '0';
        dom.loader.style.pointerEvents = 'none';
        enableAllButtons(); // will be overridden instantly if we parse status later
    }
}

function disableAllButtons() {
    Object.values(dom.buttons).forEach(btn => btn.disabled = true);
}

function enableAllButtons() {
    Object.values(dom.buttons).forEach(btn => btn.disabled = false);
}

let toastIdCount = 0;
function showToast(title, message, type = 'success') {
    const id = `toast-${++toastIdCount}`;
    const el = document.createElement('div');
    el.id = id;
    
    // Type visual bounds
    const isError = type === 'error';
    const isWarning = type === 'warning';
    
    const bgColor = isError ? 'bg-rose-950/80 border-rose-500/50' : (isWarning ? 'bg-orange-950/80 border-orange-500/50' : 'bg-brand-950/80 border-brand-500/50');
    const color = isError ? 'text-rose-400' : (isWarning ? 'text-orange-400' : 'text-brand-400');
    const icon = isError 
        ? '<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12"></path>'
        : (isWarning ? '<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M13 16h-1v-4h-1m1-4h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z"></path>' 
                     : '<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M5 13l4 4L19 7"></path>');

    el.className = `toast-enter flex items-start gap-4 p-4 w-80 max-w-sm rounded-2xl shadow-2xl border backdrop-blur-md ${bgColor} cursor-pointer`;
    el.innerHTML = `
        <div class="flex-shrink-0 pt-0.5 ${color}">
            <svg class="w-6 h-6" fill="none" stroke="currentColor" viewBox="0 0 24 24">${icon}</svg>
        </div>
        <div class="flex-1">
            <h4 class="text-sm font-bold text-slate-200 mb-1">${title}</h4>
            <p class="text-xs text-slate-400 leading-tight">${message}</p>
        </div>
    `;

    // Click to dismiss early
    el.onclick = () => dismissToast(el);

    dom.toastContainer.appendChild(el);

    // Auto dismiss
    setTimeout(() => dismissToast(el), 5000);
}

function dismissToast(el) {
    if (!el || !el.parentNode) return;
    el.classList.remove('toast-enter');
    el.classList.add('toast-exit');
    setTimeout(() => el.remove(), 300);
}

// Deploy Application function
async function deployApp() {
    if (!state.selectedVm) {
        showToast('Atención', 'Selecciona una VM primero desde el panel superior', 'warning');
        return;
    }

    const fileInput = document.getElementById('appZip');
    const exeNameInput = document.getElementById('executableName');
    const daemonNameInput = document.getElementById('daemonName');
    const destPathInput = document.getElementById('remoteDestPath');
    const paramsInput = document.getElementById('appParams');

    if (!fileInput.files.length) {
        showToast('Atención', 'Debes seleccionar un archivo .zip para desplegar', 'warning');
        return;
    }

    const file = fileInput.files[0];
    const exeName = exeNameInput.value.trim();
    const daemonName = daemonNameInput.value.trim();
    const destPath = destPathInput.value.trim();
    const params = paramsInput.value.trim();

    if (!exeName || !destPath || !daemonName) {
        showToast('Atención', 'El nombre del binario, el daemon y la carpeta destino son obligatorios', 'warning');
        return;
    }

    if (!daemonName.endsWith('.service')) {
        showToast('Atención', 'El nombre del archivo daemon debe terminar en .service', 'warning');
        return;
    }

    const formData = new FormData();
    formData.append('file', file);
    formData.append('vm_alias', state.selectedVm);
    formData.append('executable_name', exeName);
    formData.append('daemon_name', daemonName);
    formData.append('remote_path', destPath);
    formData.append('parameters', params);

    setLoading(true);
    dom.consoleOutput.textContent = `Iniciando despliegue de '${file.name}' hacia '${destPath}' en la VM '${state.selectedVm}'...\nEsto incluye extracción y ejecución del binario '${exeName}'. Por favor espera...`;

    try {
        const res = await fetch('/api/upload', {
            method: 'POST',
            body: formData
        });

        const data = await res.json();

        if (!res.ok || data.status === 'error') {
            throw new Error(data.details || data.message || 'Error durante el despliegue');
        }

        showToast('Éxito', 'Aplicación desplegada y ejecutada correctamente.', 'success');
        dom.consoleOutput.textContent += `\n\n>> ¡Despliegue y ejecución exitosos!\nMensaje del servidor: ${data.message}`;

        // Reset the file input
        fileInput.value = '';

    } catch (e) {
        showToast('Error en Despliegue', e.message, 'error');
        dom.consoleOutput.textContent += `\n\n>> FALLO:\n${e.message}`;
    } finally {
        setLoading(false);
    }
}

// Start
init();
