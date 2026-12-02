package servers

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/pufferpanel/pufferpanel/v3/config"
	"github.com/pufferpanel/pufferpanel/v3/logging"
	"github.com/pufferpanel/pufferpanel/v3/services"
)

var notifyClient = &http.Client{Timeout: 5 * time.Second}

// ValidateDiscordWebhook only accepts Discord's own webhook endpoints so the setting cannot be used to reach internal services.
func ValidateDiscordWebhook(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" {
		return errors.New("the webhook must be an https URL")
	}
	host := strings.ToLower(u.Hostname())
	if host != "discord.com" && host != "discordapp.com" && !strings.HasSuffix(host, ".discord.com") {
		return errors.New("the webhook must be a discord.com URL")
	}
	if !strings.HasPrefix(u.Path, "/api/webhooks/") {
		return errors.New("the URL is not a Discord webhook")
	}
	return nil
}

// SendDiscordNotification posts a message to the configured webhook; it does nothing when none is set.
func SendDiscordNotification(message string) error {
	webhook := config.NotifyDiscordWebhook.Value()
	if webhook == "" {
		return nil
	}
	if err := ValidateDiscordWebhook(webhook); err != nil {
		return err
	}
	body, err := json.Marshal(map[string]any{"content": message, "allowed_mentions": map[string]any{"parse": []string{}}})
	if err != nil {
		return err
	}
	res, err := notifyClient.Post(webhook, "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("discord answered with status %d", res.StatusCode)
	}
	return nil
}

func (p *Server) notifyExit(exitCode int, graceful bool) {
	webhook, recipient := config.NotifyDiscordWebhook.Value(), config.NotifyEmail.Value()
	if (webhook == "" && recipient == "") || (graceful && !config.NotifyOnStop.Value()) {
		return
	}
	name := p.Display
	if name == "" {
		name = p.Id()
	}
	message := fmt.Sprintf("🛑 Server **%s** stopped (exit code %d).", name, exitCode)
	if !graceful {
		message = fmt.Sprintf("⚠️ Server **%s** crashed (exit code %d).", name, exitCode)
	}
	if webhook != "" {
		go func() {
			if err := SendDiscordNotification(message); err != nil {
				p.Log(logging.Error, "Failed to send notification for server %s: %s", p.Id(), err)
			}
		}()
	}
	if recipient != "" {
		go func() {
			if err := services.GetEmailService().SendEmail(recipient, "serverAlert", map[string]interface{}{"Message": message}, false); err != nil {
				p.Log(logging.Error, "Failed to email notification for server %s: %s", p.Id(), err)
			}
		}()
	}
}
