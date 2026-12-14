package config

import "testing"

func TestLoadRequiresSecureDatabaseAndJWTSettings(t *testing.T) {
	t.Setenv("RMS_MONGODB_URI", "")
	t.Setenv("RMS_JWT_SECRET", "")
	if _, err := Load(); err == nil {
		t.Fatal("expected required configuration error")
	}
	t.Setenv("RMS_MONGODB_URI", "mongodb://127.0.0.1/rms")
	t.Setenv("RMS_JWT_SECRET", "01234567890123456789012345678901")
	t.Setenv("RMS_DEVICE_TOKENS_JSON", `{"kali-01":"01234567890123456789012345678901","linux-01":"01234567890123456789012345678901","linux-02":"01234567890123456789012345678901","sim-01":"01234567890123456789012345678901","windows-01":"01234567890123456789012345678901"}`)
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.MongoDatabase != "rms" || c.ConsecutiveBreaches != 3 {
		t.Fatalf("defaults not applied: %+v", c)
	}
}
