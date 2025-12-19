package ocpp

import (
	"github.com/lorenzodonini/ocpp-go/ocpp1.6/firmware"
)

// OnFirmwareStatusNotification handles firmware status notifications from charge points
func (cs *CS) OnFirmwareStatusNotification(chargepointID string, request *firmware.FirmwareStatusNotificationRequest) (confirmation *firmware.FirmwareStatusNotificationConfirmation, err error) {
	cs.log.DEBUG.Printf("charger %s firmware status: %s", chargepointID, request.Status)
	return firmware.NewFirmwareStatusNotificationConfirmation(), nil
}

// OnGetDiagnostics handles diagnostic requests (not implemented - we don't request diagnostics)
func (cs *CS) OnGetDiagnostics(chargepointID string, request *firmware.GetDiagnosticsRequest) (confirmation *firmware.GetDiagnosticsConfirmation, err error) {
	cs.log.DEBUG.Printf("charger %s diagnostics request (not supported)", chargepointID)
	return firmware.NewGetDiagnosticsConfirmation(), nil
}

// OnDiagnosticsStatusNotification handles diagnostics status notifications
func (cs *CS) OnDiagnosticsStatusNotification(chargepointID string, request *firmware.DiagnosticsStatusNotificationRequest) (confirmation *firmware.DiagnosticsStatusNotificationConfirmation, err error) {
	cs.log.DEBUG.Printf("charger %s diagnostics status: %s", chargepointID, request.Status)
	return firmware.NewDiagnosticsStatusNotificationConfirmation(), nil
}
