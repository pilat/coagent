package managers

import (
	"fmt"
	"math"
	"strings"

	"github.com/pilat/coagent/internal/config"
)

const (
	driverTelegram = "telegram"
	driverOpenAI   = "openai"

	defaultTelegramSendChunkDelayMS = 100
	defaultTelegramPollTimeoutSec   = 30
)

// checkEntries validates the managers section and fills in driver defaults.
// Loading the configuration does neither while the managers are parked.
func checkEntries(cfg *config.UnifiedConfig) error {
	seen := make(map[string]struct{}, len(cfg.Managers))
	for i := range cfg.Managers {
		if strings.TrimSpace(cfg.Managers[i].ID) == "" {
			return fmt.Errorf("manager at index %d has no id specified", i)
		}

		if err := checkEntry(&cfg.Managers[i], seen, cfg.Providers); err != nil {
			return err
		}
	}

	return nil
}

func checkEntry(
	m *config.ManagerEntry,
	seen map[string]struct{},
	providers map[string]config.ProviderEntry,
) error {
	if _, exists := seen[m.ID]; exists {
		return fmt.Errorf("duplicate manager id %q", m.ID)
	}

	seen[m.ID] = struct{}{}

	if m.Driver == "" {
		return fmt.Errorf("manager %q has no driver specified", m.ID)
	}

	if m.Driver != driverTelegram {
		return fmt.Errorf("manager %q has unknown driver %q, must be one of: telegram", m.ID, m.Driver)
	}

	if m.Enabled == nil {
		return fmt.Errorf("manager %q requires \"enabled\" to be set", m.ID)
	}

	return checkTelegramEntry(m, providers)
}

func checkTelegramEntry(m *config.ManagerEntry, providers map[string]config.ProviderEntry) error {
	if m.BotToken == "" {
		return fmt.Errorf("manager %q (driver: telegram) requires \"bot_token\" to be set", m.ID)
	}

	if len(m.AllowedUserIDs) != 1 || m.AllowedUserIDs[0] <= 0 {
		return fmt.Errorf(
			"manager %q (driver: telegram) requires exactly one positive \"allowed_user_ids\" entry",
			m.ID,
		)
	}

	applyTelegramDefaults(m)

	if m.SendChunkDelayMS < 0 {
		return fmt.Errorf("manager %q (driver: telegram) requires \"send_chunk_delay_ms\" to be >= 0", m.ID)
	}

	if m.PollTimeoutSec < 0 {
		return fmt.Errorf("manager %q (driver: telegram) requires \"poll_timeout_sec\" to be >= 0", m.ID)
	}

	const maxPollTimeoutSec = math.MaxInt64 / 1_000_000_000
	if int64(m.PollTimeoutSec) > maxPollTimeoutSec-15 {
		return fmt.Errorf("manager %q (driver: telegram) poll_timeout_sec overflows time.Duration", m.ID)
	}

	return checkTelegramWhisper(m, providers)
}

func applyTelegramDefaults(m *config.ManagerEntry) {
	if m.SendChunkDelayMS == 0 {
		m.SendChunkDelayMS = defaultTelegramSendChunkDelayMS
	}

	if m.PollTimeoutSec == 0 {
		m.PollTimeoutSec = defaultTelegramPollTimeoutSec
	}
}

func checkTelegramWhisper(m *config.ManagerEntry, providers map[string]config.ProviderEntry) error {
	if m.Whisper == nil {
		return nil
	}

	if m.Whisper.Provider == "" || m.Whisper.Model == "" {
		return fmt.Errorf("manager %q (driver: telegram) requires both whisper.provider and whisper.model", m.ID)
	}

	p, ok := providers[m.Whisper.Provider]
	if !ok {
		return fmt.Errorf("manager %q whisper references unknown provider %q", m.ID, m.Whisper.Provider)
	}

	if p.Driver != driverOpenAI {
		return fmt.Errorf("manager %q whisper provider %q must use driver \"openai\"", m.ID, m.Whisper.Provider)
	}

	return nil
}
