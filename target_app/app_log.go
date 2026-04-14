package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const logFileName = "registro.txt"

func main() {
	// Obtener la ruta del ejecutable para crear el archivo en la misma carpeta
	execPath, err := os.Executable()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error al obtener la ruta del ejecutable: %v\n", err)
		os.Exit(1)
	}
	execDir := filepath.Dir(execPath)
	logFilePath := filepath.Join(execDir, logFileName)

	// Determinar el último número de secuencia leyendo el archivo existente
	lastSeq := 0
	if file, err := os.Open(logFilePath); err == nil {
		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" {
				continue
			}
			// Extraer el primer campo (número de secuencia)
			parts := strings.Fields(line)
			if len(parts) >= 1 {
				if num, err := strconv.Atoi(parts[0]); err == nil {
					if num > lastSeq {
						lastSeq = num
					}
				}
			}
		}
		file.Close()
	}

	// Calcular el nuevo número de secuencia
	newSeq := lastSeq + 1

	// Obtener la fecha y hora actual
	now := time.Now()
	fecha := now.Format("2006-01-02")
	hora := now.Format("15:04:05")

	// Construir la nueva línea
	newLine := fmt.Sprintf("%d %s %s", newSeq, fecha, hora)

	// Abrir el archivo en modo append (o crearlo si no existe)
	file, err := os.OpenFile(logFilePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error al abrir el archivo de registro: %v\n", err)
		os.Exit(1)
	}

	// Escribir la nueva línea
	_, err = fmt.Fprintln(file, newLine)
	if err != nil {
		file.Close()
		fmt.Fprintf(os.Stderr, "Error al escribir en el archivo: %v\n", err)
		os.Exit(1)
	}

	// Forzar escritura a disco y cerrar el archivo
	if err := file.Sync(); err != nil {
		file.Close()
		fmt.Fprintf(os.Stderr, "Error al sincronizar el archivo: %v\n", err)
		os.Exit(1)
	}

	if err := file.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "Error al cerrar el archivo: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Registro añadido: %s\n", newLine)
}
