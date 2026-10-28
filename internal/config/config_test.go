package config

import "testing"

func TestMattermostEnabled(t *testing.T) {
	tests := []struct {
		name   string
		config Config
		want   bool
	}{
		{
			name:   "disabled when base URL is empty",
			config: Config{},
			want:   false,
		},
		{
			name: "disabled when base URL contains only spaces",
			config: Config{
				Integrations: IntegrationsConfig{
					MattermostBaseURL: "   ",
				},
			},
			want: false,
		},
		{
			name: "enabled when base URL is set",
			config: Config{
				Integrations: IntegrationsConfig{
					MattermostBaseURL: "https://mattermost.example.com",
				},
			},
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.config.MattermostEnabled(); got != tt.want {
				t.Errorf("MattermostEnabled() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestDefaultsMattermostDisabled(t *testing.T) {
	config := Defaults()

	if config.MattermostEnabled() {
		t.Fatal("Mattermost must be disabled by default")
	}
	if config.Integrations.MattermostBaseURL != "" {
		t.Errorf(
			"MattermostBaseURL = %q, want empty string",
			config.Integrations.MattermostBaseURL,
		)
	}
}
