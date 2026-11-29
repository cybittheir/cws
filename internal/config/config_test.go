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

func TestPublicBaseURL(t *testing.T) {
	cases := []struct {
		secure bool
		port   int
		want   string
	}{
		{false, 8080, "http://cs.alpha.example:8080"},
		{false, 80, "http://cs.alpha.example"},
		{true, 443, "https://cs.alpha.example"},
		{true, 0, "https://cs.alpha.example"},
		{true, 8443, "https://cs.alpha.example:8443"},
	}

	for _, tc := range cases {
		c := Defaults()
		c.Security.CookieSecure = tc.secure
		c.Server.PublicPort = tc.port

		if got := c.PublicBaseURL("cs.alpha.example"); got != tc.want {
			t.Errorf("secure=%v port=%d: got %q, want %q", tc.secure, tc.port, got, tc.want)
		}
	}
}

func TestIsAdminHost(t *testing.T) {
	c := Defaults()
	c.Server.AdminHosts = []string{"Admin.Workspace.Example", "10.0.0.5"}

	for host, want := range map[string]bool{
		"admin.workspace.example": true,
		"10.0.0.5":                true,
		"127.0.0.1":               false,
		"cs.alpha.example":        false,
	} {
		if got := c.IsAdminHost(host); got != want {
			t.Errorf("IsAdminHost(%q) = %v, want %v", host, got, want)
		}
	}

	c.Server.AdminHosts = nil

	if !c.IsAdminHost("127.0.0.1") || !c.IsAdminHost("localhost") || c.IsAdminHost("cs.alpha.example") {
		t.Error("an empty list must fall back to loopback names only")
	}
}
