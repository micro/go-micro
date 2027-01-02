package env

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
	"time"

	"go-micro.dev/v6/config/source"
)

func TestEnv_Read(t *testing.T) {
	expected := map[string]map[string]string{
		"database": {
			"host":       "localhost",
			"password":   "password",
			"datasource": "user:password@tcp(localhost:port)/db?charset=utf8mb4&parseTime=True&loc=Local",
		},
	}

	os.Setenv("DATABASE_HOST", "localhost")
	os.Setenv("DATABASE_PASSWORD", "password")
	os.Setenv("DATABASE_DATASOURCE", "user:password@tcp(localhost:port)/db?charset=utf8mb4&parseTime=True&loc=Local")

	source := NewSource()
	c, err := source.Read()
	if err != nil {
		t.Error(err)
	}

	var actual map[string]interface{}
	if err := json.Unmarshal(c.Data, &actual); err != nil {
		t.Error(err)
	}

	actualDB := actual["database"].(map[string]interface{})

	for k, v := range expected["database"] {
		a := actualDB[k]

		if a != v {
			t.Errorf("expected %v got %v", v, a)
		}
	}
}

func TestEnvvar_Prefixes(t *testing.T) {
	os.Setenv("APP_DATABASE_HOST", "localhost")
	os.Setenv("APP_DATABASE_PASSWORD", "password")
	os.Setenv("VAULT_ADDR", "vault:1337")
	os.Setenv("MICRO_REGISTRY", "mdns")

	var prefixtests = []struct {
		prefixOpts   []source.Option
		expectedKeys []string
	}{
		{[]source.Option{WithPrefix("APP", "MICRO")}, []string{"app", "micro"}},
		{[]source.Option{WithPrefix("MICRO"), WithStrippedPrefix("APP")}, []string{"database", "micro"}},
		{[]source.Option{WithPrefix("MICRO"), WithStrippedPrefix("APP")}, []string{"database", "micro"}},
	}

	for _, pt := range prefixtests {
		source := NewSource(pt.prefixOpts...)

		c, err := source.Read()
		if err != nil {
			t.Error(err)
		}

		var actual map[string]interface{}
		if err := json.Unmarshal(c.Data, &actual); err != nil {
			t.Error(err)
		}

		// assert other prefixes ignored
		if l := len(actual); l != len(pt.expectedKeys) {
			t.Errorf("expected %v top keys, got %v", len(pt.expectedKeys), l)
		}

		for _, k := range pt.expectedKeys {
			if !containsKey(actual, k) {
				t.Errorf("expected key %v, not found", k)
			}
		}
	}
}

func TestEnvvar_WatchNextNoOpsUntilStop(t *testing.T) {
	src := NewSource(WithStrippedPrefix("GOMICRO_"))
	w, err := src.Watch()
	if err != nil {
		t.Error(err)
	}

	go func() {
		time.Sleep(50 * time.Millisecond)
		w.Stop()
	}()

	if _, err := w.Next(); err != source.ErrWatcherStopped {
		t.Errorf("expected watcher stopped error, got %v", err)
	}
}

func TestEnv_AsString(t *testing.T) {
	want := map[string]string{
		"code":   "0123",
		"id":     "123456789012345678",
		"flag":   "true",
		"short":  "T",
		"signed": "-5",
		"host":   "localhost",
	}

	t.Setenv("GOMICRO_ASSTRING_CODE", want["code"])
	t.Setenv("GOMICRO_ASSTRING_ID", want["id"])
	t.Setenv("GOMICRO_ASSTRING_FLAG", want["flag"])
	t.Setenv("GOMICRO_ASSTRING_SHORT", want["short"])
	t.Setenv("GOMICRO_ASSTRING_SIGNED", want["signed"])
	t.Setenv("GOMICRO_ASSTRING_HOST", want["host"])

	src := NewSource(WithStrippedPrefix("GOMICRO_ASSTRING"), AsString())
	cs, err := src.Read()
	if err != nil {
		t.Fatalf("Read() failed: %v", err)
	}

	var actual map[string]interface{}
	if err := json.Unmarshal(cs.Data, &actual); err != nil {
		t.Fatalf("Unmarshal() failed: %v", err)
	}

	for k, expected := range want {
		got, ok := actual[k].(string)
		if !ok {
			t.Errorf("key %q has type %T (%v), want string %q", k, actual[k], actual[k], expected)
			continue
		}
		if got != expected {
			t.Errorf("key %q = %q, want %q", k, got, expected)
		}
	}
}

func TestEnv_AsStringLeadingZeroChangeUpdatesChangeSet(t *testing.T) {
	t.Setenv("GOMICRO_ASSTRING_CHANGE_CODE", "0123")
	src := NewSource(WithStrippedPrefix("GOMICRO_ASSTRING_CHANGE"), AsString())

	cs1, err := src.Read()
	if err != nil {
		t.Fatalf("first Read() failed: %v", err)
	}

	t.Setenv("GOMICRO_ASSTRING_CHANGE_CODE", "123")
	cs2, err := src.Read()
	if err != nil {
		t.Fatalf("second Read() failed: %v", err)
	}

	if bytes.Equal(cs1.Data, cs2.Data) {
		t.Fatalf("ChangeSet.Data did not change for 0123 -> 123: %s", cs1.Data)
	}
	if cs1.Checksum == cs2.Checksum || cs1.Sum() == cs2.Sum() {
		t.Fatalf("ChangeSet checksum did not change for 0123 -> 123: %s", cs1.Checksum)
	}

	var first, second map[string]string
	if err := json.Unmarshal(cs1.Data, &first); err != nil {
		t.Fatalf("unmarshal first changeset: %v", err)
	}
	if err := json.Unmarshal(cs2.Data, &second); err != nil {
		t.Fatalf("unmarshal second changeset: %v", err)
	}
	if first["code"] != "0123" || second["code"] != "123" {
		t.Fatalf("got %q -> %q, want %q -> %q", first["code"], second["code"], "0123", "123")
	}
}

func TestEnv_DefaultConvertsNumbersAndBooleans(t *testing.T) {
	t.Setenv("GOMICRO_DEFAULT_PORT", "3306")
	t.Setenv("GOMICRO_DEFAULT_CODE", "0123")
	t.Setenv("GOMICRO_DEFAULT_ENABLED", "true")
	t.Setenv("GOMICRO_DEFAULT_HOST", "localhost")

	src := NewSource(WithStrippedPrefix("GOMICRO_DEFAULT"))
	cs, err := src.Read()
	if err != nil {
		t.Fatalf("Read() failed: %v", err)
	}

	var actual map[string]interface{}
	if err := json.Unmarshal(cs.Data, &actual); err != nil {
		t.Fatalf("Unmarshal() failed: %v", err)
	}

	if got, ok := actual["port"].(float64); !ok || got != 3306 {
		t.Errorf("port = %#v (%T), want float64(3306)", actual["port"], actual["port"])
	}
	if got, ok := actual["code"].(float64); !ok || got != 123 {
		t.Errorf("code = %#v (%T), want float64(123)", actual["code"], actual["code"])
	}
	if got, ok := actual["enabled"].(bool); !ok || !got {
		t.Errorf("enabled = %#v (%T), want true", actual["enabled"], actual["enabled"])
	}
	if got, ok := actual["host"].(string); !ok || got != "localhost" {
		t.Errorf("host = %#v (%T), want %q", actual["host"], actual["host"], "localhost")
	}
}

func containsKey(m map[string]interface{}, s string) bool {
	for k := range m {
		if k == s {
			return true
		}
	}
	return false
}
