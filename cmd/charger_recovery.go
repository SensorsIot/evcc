package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/evcc-io/evcc/server/db"
	"github.com/evcc-io/evcc/util/config"
	"github.com/spf13/cobra"
)

// chargerRecoveryCmd represents the charger recovery command
var chargerRecoveryCmd = &cobra.Command{
	Use:   "charger-recovery",
	Short: "Wipe all charger definitions from database and YAML",
	Long: `Wipe all charger definitions from database and YAML configuration.

This command will:
- Delete all charger configurations from the database
- Comment out the chargers section in your YAML file
- Create a timestamped backup of your configuration
- Optionally reboot the system

Use this when chargers are causing startup issues or connection problems.`,
	Run: runChargerRecovery,
}

func init() {
	rootCmd.AddCommand(chargerRecoveryCmd)
	chargerRecoveryCmd.Flags().BoolP("reboot", "r", false, "Reboot system after wiping chargers")
	chargerRecoveryCmd.Flags().BoolP("yes", "y", false, "Skip confirmation prompt")
}

func runChargerRecovery(cmd *cobra.Command, args []string) {
	skipConfirm := cmd.Flag("yes").Changed
	shouldReboot := cmd.Flag("reboot").Changed

	// Confirm action
	if !skipConfirm {
		fmt.Println("⚠️  WARNING ⚠️")
		fmt.Println()
		fmt.Println("This will:")
		fmt.Println("1. Delete ALL charger definitions from the database")
		fmt.Println("2. Comment out the chargers section in evcc.yaml")
		fmt.Println("3. Create a backup of your current configuration")
		if shouldReboot {
			fmt.Println("4. REBOOT the system")
		}
		fmt.Println()
		fmt.Print("Are you sure you want to continue? (yes/no): ")

		var response string
		fmt.Scanln(&response)
		if strings.ToLower(response) != "yes" {
			log.INFO.Println("Operation cancelled")
			return
		}
	}

	log.INFO.Println("Starting charger recovery process...")

	// Load config
	if err := loadConfigFile(&conf, !cmd.Flag(flagIgnoreDatabase).Changed); err != nil {
		log.FATAL.Fatal(err)
	}

	// Setup database
	if err := configureDatabase(conf.Database); err != nil {
		log.FATAL.Fatal(err)
	}

	// Delete all chargers from database
	deletedCount := 0
	chargers := config.Chargers().Devices()

	for _, charger := range chargers {
		chargerName := charger.Config().Name
		log.INFO.Printf("Deleting charger from database: %s", chargerName)

		if configurableCharger, ok := charger.(config.ConfigurableDevice[any]); ok {
			if err := configurableCharger.Delete(); err != nil {
				log.WARN.Printf("Failed to delete charger %s from database: %v", chargerName, err)
			} else {
				deletedCount++
				log.INFO.Printf("Successfully deleted charger from database: %s", chargerName)
			}
		}

		// Delete from handler
		if err := config.Chargers().Delete(chargerName); err != nil {
			log.WARN.Printf("Failed to delete charger %s from handler: %v", chargerName, err)
		}
	}

	log.INFO.Printf("Deleted %d charger(s) from database", deletedCount)

	// Comment out chargers in YAML
	yamlPath := cfgFile
	if yamlPath == "" {
		// Try to get from viper
		if configUsed := viper.ConfigFileUsed(); configUsed != "" {
			yamlPath = configUsed
		} else {
			yamlPath = "/etc/evcc.yaml"
		}
	}

	log.INFO.Printf("Modifying YAML file: %s", yamlPath)

	if err := commentOutChargersInYAML(yamlPath); err != nil {
		log.FATAL.Fatalf("Failed to modify YAML file: %v", err)
	}

	log.INFO.Println("Successfully commented out chargers in YAML")

	// Wait for database operations to complete
	db.Instance.Commit()

	log.INFO.Println("✓ Charger recovery completed successfully!")
	fmt.Println()
	fmt.Printf("Deleted %d charger(s) from database\n", deletedCount)
	fmt.Printf("Configuration backed up and modified\n")

	// Reboot if requested
	if shouldReboot {
		log.WARN.Println("Rebooting system in 2 seconds...")
		time.Sleep(2 * time.Second)

		if err := rebootSystem(); err != nil {
			log.ERROR.Printf("Failed to reboot system: %v", err)
			log.ERROR.Println("Please reboot manually: sudo systemctl reboot")
		}
	} else {
		fmt.Println()
		fmt.Println("Please restart evcc to apply changes:")
		fmt.Println("  sudo systemctl restart evcc")
	}
}

// commentOutChargersInYAML comments out the chargers section in evcc.yaml
func commentOutChargersInYAML(yamlPath string) error {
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

	log.INFO.Printf("Created backup at: %s", backupPath)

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
	log.WARN.Println("Executing system reboot...")

	// Try systemctl reboot first (most Linux systems)
	cmd := exec.Command("sudo", "systemctl", "reboot")
	if err := cmd.Run(); err != nil {
		log.WARN.Printf("systemctl reboot failed: %v, trying reboot command", err)

		// Fallback to reboot command
		cmd = exec.Command("sudo", "reboot")
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("failed to reboot: %w", err)
		}
	}

	return nil
}
