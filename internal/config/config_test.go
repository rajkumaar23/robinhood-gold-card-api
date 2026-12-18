package config

import "testing"

func TestLoadDefaults(t *testing.T) {
	t.Setenv("PORT", "")
	t.Setenv("CORS_ALLOWED_ORIGINS", "")

	cfg := Load()
	if cfg.Port != "8080" {
		t.Errorf("Port = %q, want 8080", cfg.Port)
	}
	if cfg.CORS.AllowAll {
		t.Error("AllowAll = true, want false when CORS_ALLOWED_ORIGINS is unset")
	}
	if len(cfg.CORS.AllowedOrigins) != 0 {
		t.Errorf("AllowedOrigins = %v, want empty", cfg.CORS.AllowedOrigins)
	}
}

func TestLoadPortOverride(t *testing.T) {
	t.Setenv("PORT", "9999")
	t.Setenv("CORS_ALLOWED_ORIGINS", "")

	if cfg := Load(); cfg.Port != "9999" {
		t.Errorf("Port = %q, want 9999", cfg.Port)
	}
}

func TestLoadCORSAllowAll(t *testing.T) {
	t.Setenv("PORT", "")
	t.Setenv("CORS_ALLOWED_ORIGINS", " * ")

	cfg := Load()
	if !cfg.CORS.AllowAll {
		t.Error("AllowAll = false, want true for CORS_ALLOWED_ORIGINS=*")
	}
	if len(cfg.CORS.AllowedOrigins) != 0 {
		t.Errorf("AllowedOrigins = %v, want empty when * is set", cfg.CORS.AllowedOrigins)
	}
}

func TestLoadCORSList(t *testing.T) {
	t.Setenv("PORT", "")
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://a.example, https://b.example ,,")

	cfg := Load()
	if cfg.CORS.AllowAll {
		t.Error("AllowAll = true, want false for an explicit origin list")
	}
	want := []string{"https://a.example", "https://b.example"}
	if len(cfg.CORS.AllowedOrigins) != len(want) {
		t.Fatalf("AllowedOrigins = %v, want %v", cfg.CORS.AllowedOrigins, want)
	}
	for i, w := range want {
		if cfg.CORS.AllowedOrigins[i] != w {
			t.Errorf("AllowedOrigins[%d] = %q, want %q", i, cfg.CORS.AllowedOrigins[i], w)
		}
	}
}
