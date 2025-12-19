package server

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/evcc-io/evcc/util"
	"github.com/evcc-io/evcc/util/config"
)

var recoveryLog = util.NewLogger("charger-recovery")

// wipeChargersHandler wipes all charger definitions from database and YAML, then reboots
func wipeChargersHandler(w http.ResponseWriter, r *http.Request) {
	recoveryLog.INFO.Println("wipeChargersHandler called")

	if r.Method != http.MethodPost {
		recoveryLog.WARN.Printf("Invalid method: %s", r.Method)
		jsonError(w, http.StatusMethodNotAllowed, fmt.Errorf("method not allowed"))
		return
	}

	recoveryLog.WARN.Println("Charger recovery initiated: wiping all charger definitions")

	// Get all chargers
	chargers := config.Chargers().Devices()
	deletedCount := 0

	// Delete all chargers from database (if they're configurable devices)
	for _, charger := range chargers {
		chargerName := charger.Config().Name
		recoveryLog.INFO.Printf("Deleting charger from database: %s", chargerName)

		if configurableCharger, ok := charger.(config.ConfigurableDevice[any]); ok {
			if err := configurableCharger.Delete(); err != nil {
				recoveryLog.WARN.Printf("Failed to delete charger %s from database: %v", chargerName, err)
			} else {
				deletedCount++
				recoveryLog.INFO.Printf("Successfully deleted charger from database: %s", chargerName)
			}
		}

		// Delete from handler
		if err := config.Chargers().Delete(chargerName); err != nil {
			recoveryLog.WARN.Printf("Failed to delete charger %s from handler: %v", chargerName, err)
		}
	}

	recoveryLog.INFO.Printf("Deleted %d chargers from database", deletedCount)

	// Comment out chargers in YAML
	if err := commentOutChargersInYAML(); err != nil {
		recoveryLog.ERROR.Printf("Failed to modify YAML file: %v", err)
		jsonError(w, http.StatusInternalServerError, fmt.Errorf("failed to modify config file: %w", err))
		return
	}

	recoveryLog.INFO.Println("Successfully commented out chargers in YAML")

	// Send success response
	jsonWrite(w, map[string]any{
		"success": true,
		"message": "All charger definitions wiped. System will reboot in 2 seconds.",
		"deleted": deletedCount,
	})

	// Trigger reboot after a short delay (allow response to be sent)
	go func() {
		recoveryLog.WARN.Println("Rebooting system in 2 seconds...")
		time.Sleep(2 * time.Second)

		if err := rebootSystem(); err != nil {
			recoveryLog.ERROR.Printf("Failed to reboot system: %v", err)
		}
	}()
}

// commentOutChargersInYAML comments out the chargers section in evcc.yaml
func commentOutChargersInYAML() error {
	yamlPath := "/etc/evcc.yaml"

	// Read current YAML file
	content, err := os.ReadFile(yamlPath)
	if err != nil {
		return fmt.Errorf("failed to read YAML file: %w", err)
	}

	// Backup original file to /var/lib/evcc (where evcc has write permissions)
	backupPath := "/var/lib/evcc/evcc.yaml.backup-" + time.Now().Format("20060102-150405")
	if err := os.WriteFile(backupPath, content, 0644); err != nil {
		return fmt.Errorf("failed to create backup: %w", err)
	}

	recoveryLog.INFO.Printf("Created backup at: %s", backupPath)

	// Parse and modify YAML
	lines := strings.Split(string(content), "\n")
	var modifiedLines []string
	inChargersSection := false
	chargersIndent := 0

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)

		// Detect start of chargers section
		if trimmed == "chargers:" || strings.HasPrefix(trimmed, "chargers:") {
			inChargersSection = true
			// Calculate indentation level
			chargersIndent = len(line) - len(strings.TrimLeft(line, " \t"))
			modifiedLines = append(modifiedLines, "# CHARGERS DISABLED BY RECOVERY - "+line)
			continue
		}

		// If in chargers section, check if we've exited
		if inChargersSection {
			// Get current line indentation
			currentIndent := len(line) - len(strings.TrimLeft(line, " \t"))

			// Exit chargers section if:
			// 1. We hit a non-indented line (new top-level section)
			// 2. We hit a line with same or less indentation as "chargers:" (new section at same level)
			if trimmed != "" && !strings.HasPrefix(trimmed, "#") {
				if currentIndent <= chargersIndent {
					inChargersSection = false
				}
			}
		}

		// Comment out lines in chargers section
		if inChargersSection && trimmed != "" && !strings.HasPrefix(trimmed, "#") {
			modifiedLines = append(modifiedLines, "# "+line)
		} else {
			modifiedLines = append(modifiedLines, line)
		}
	}

	// Write modified content
	modifiedContent := strings.Join(modifiedLines, "\n")
	if err := os.WriteFile(yamlPath, []byte(modifiedContent), 0644); err != nil {
		return fmt.Errorf("failed to write modified YAML: %w", err)
	}

	return nil
}

// rebootSystem triggers a system reboot
func rebootSystem() error {
	recoveryLog.WARN.Println("Executing system reboot...")

	// Try systemctl reboot first (most Linux systems)
	cmd := exec.Command("sudo", "systemctl", "reboot")
	if err := cmd.Run(); err != nil {
		recoveryLog.WARN.Printf("systemctl reboot failed: %v, trying reboot command", err)

		// Fallback to reboot command
		cmd = exec.Command("sudo", "reboot")
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("failed to reboot: %w", err)
		}
	}

	return nil
}
