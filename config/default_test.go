package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"go-micro.dev/v6/config/loader"
	loadermemory "go-micro.dev/v6/config/loader/memory"
	"go-micro.dev/v6/config/reader"
	"go-micro.dev/v6/config/source"
	"go-micro.dev/v6/config/source/env"
	"go-micro.dev/v6/config/source/file"
	"go-micro.dev/v6/config/source/memory"
)

type closeTrackingLoader struct {
	loader.Loader
	err   error
	calls int
}

func (l *closeTrackingLoader) Close() error {
	l.calls++
	return l.err
}

func createFileForIssue18(t *testing.T, content string) *os.File {
	data := []byte(content)
	path := filepath.Join(os.TempDir(), fmt.Sprintf("file.%d", time.Now().UnixNano()))
	fh, err := os.Create(path)
	if err != nil {
		t.Error(err)
	}
	_, err = fh.Write(data)
	if err != nil {
		t.Error(err)
	}

	return fh
}

func createFileForTest(t *testing.T) *os.File {
	data := []byte(`{"foo": "bar"}`)
	path := filepath.Join(os.TempDir(), fmt.Sprintf("file.%d", time.Now().UnixNano()))
	fh, err := os.Create(path)
	if err != nil {
		t.Error(err)
	}
	_, err = fh.Write(data)
	if err != nil {
		t.Error(err)
	}

	return fh
}

func TestConfigCloseConcurrentIdempotent(t *testing.T) {
	conf, err := NewConfig(WithWatcherDisabled())
	if err != nil {
		t.Fatalf("Expected no error but got %v", err)
	}

	const goroutines = 64
	var wg sync.WaitGroup
	wg.Add(goroutines)
	for i := 0; i < goroutines; i++ {
		go func() {
			defer wg.Done()
			if err := conf.Close(); err != nil {
				t.Errorf("Expected close to be idempotent but got %v", err)
			}
		}()
	}
	wg.Wait()

	if err := conf.Close(); err != nil {
		t.Fatalf("Expected repeated close to be idempotent but got %v", err)
	}
}

func TestConfigCloseClosesLoader(t *testing.T) {
	wantErr := errors.New("loader close failed")
	l := &closeTrackingLoader{
		Loader: loadermemory.NewLoader(loadermemory.WithWatcherDisabled()),
		err:    wantErr,
	}
	conf, err := NewConfig(WithLoader(l), WithWatcherDisabled())
	if err != nil {
		t.Fatalf("Expected no error but got %v", err)
	}

	if err := conf.Close(); !errors.Is(err, wantErr) {
		t.Fatalf("Expected loader close error %v but got %v", wantErr, err)
	}
	if err := conf.Close(); err != nil {
		t.Fatalf("Expected repeated close to be idempotent but got %v", err)
	}
	if l.calls != 1 {
		t.Fatalf("Expected loader to be closed once but got %d calls", l.calls)
	}
}

func TestConfigLoadWithGoodFile(t *testing.T) {
	fh := createFileForTest(t)
	path := fh.Name()
	defer func() {
		fh.Close()
		os.Remove(path)
	}()

	// Create new config
	conf, err := NewConfig()
	if err != nil {
		t.Fatalf("Expected no error but got %v", err)
	}
	// Load file source
	if err := conf.Load(file.NewSource(
		file.WithPath(path),
	)); err != nil {
		t.Fatalf("Expected no error but got %v", err)
	}
}

func TestConfigLoadWithInvalidFile(t *testing.T) {
	fh := createFileForTest(t)
	path := fh.Name()
	defer func() {
		fh.Close()
		os.Remove(path)
	}()

	// Create new config
	conf, err := NewConfig()
	if err != nil {
		t.Fatalf("Expected no error but got %v", err)
	}
	// Load file source
	err = conf.Load(file.NewSource(
		file.WithPath(path),
		file.WithPath("/i/do/not/exists.json"),
	))

	if err == nil {
		t.Fatal("Expected error but none !")
	}
	if !strings.Contains(fmt.Sprintf("%v", err), "/i/do/not/exists.json") {
		t.Fatalf("Expected error to contain the unexisting file but got %v", err)
	}
}

func TestConfigMerge(t *testing.T) {
	fh := createFileForIssue18(t, `{
  "amqp": {
    "host": "rabbit.platform",
    "port": 80
  },
  "handler": {
    "exchange": "springCloudBus"
  }
}`)
	path := fh.Name()
	defer func() {
		fh.Close()
		os.Remove(path)
	}()
	os.Setenv("AMQP_HOST", "rabbit.testing.com")

	conf, err := NewConfig()
	if err != nil {
		t.Fatalf("Expected no error but got %v", err)
	}
	if err := conf.Load(
		file.NewSource(
			file.WithPath(path),
		),
		env.NewSource(),
	); err != nil {
		t.Fatalf("Expected no error but got %v", err)
	}

	actualHost, err := conf.Get("amqp", "host")
	if err != nil {
		t.Fatal(err)
	}
	host := actualHost.String("backup")
	if host != "rabbit.testing.com" {
		t.Fatalf("Expected %v but got %v",
			"rabbit.testing.com",
			host)
	}
}

func TestConfigEnvAsString(t *testing.T) {
	for _, value := range []string{"0123", "12345", "-5", "+5", "123456789012345678", "true", "T"} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("GOMICRO_DB_PASSWORD", value)
			conf, err := NewConfig(WithWatcherDisabled())
			if err != nil {
				t.Fatal(err)
			}
			defer conf.Close()

			if err := conf.Load(env.NewSource(env.WithStrippedPrefix("GOMICRO"), env.AsString())); err != nil {
				t.Fatal(err)
			}

			v, err := conf.Get("db", "password")
			if err != nil {
				t.Fatal(err)
			}
			if got := v.String("default"); got != value {
				t.Errorf("String() = %q, want %q", got, value)
			}
			if got := v.StringSlice(nil); !reflect.DeepEqual(got, []string{value}) {
				t.Errorf("StringSlice() = %q, want %q", got, []string{value})
			}

			db, err := conf.Get("db")
			if err != nil {
				t.Fatal(err)
			}
			if got := db.StringMap(nil)["password"]; got != value {
				t.Errorf("StringMap()[password] = %q, want %q", got, value)
			}

			var scanned struct {
				DB struct {
					Password string
				}
			}
			if err := conf.Scan(&scanned); err != nil {
				t.Fatalf("Scan into string field failed: %v", err)
			}
			if scanned.DB.Password != value {
				t.Errorf("Scan().DB.Password = %q, want %q", scanned.DB.Password, value)
			}
		})
	}

	// Typed getters still parse string values, while Scan into non-string fields
	// fails because values are encoded as JSON strings.
	t.Setenv("GOMICRO_DB_CODE", "0123")
	t.Setenv("GOMICRO_DB_SSL", "true")
	conf, err := NewConfig(WithWatcherDisabled())
	if err != nil {
		t.Fatal(err)
	}
	defer conf.Close()

	if err := conf.Load(env.NewSource(env.WithStrippedPrefix("GOMICRO"), env.AsString())); err != nil {
		t.Fatal(err)
	}

	codeVal, err := conf.Get("db", "code")
	if err != nil {
		t.Fatal(err)
	}
	if got := codeVal.Int(0); got != 123 {
		t.Errorf("Int() = %d, want 123", got)
	}

	sslVal, err := conf.Get("db", "ssl")
	if err != nil {
		t.Fatal(err)
	}
	if got := sslVal.Bool(false); !got {
		t.Errorf("Bool() = %v, want true", got)
	}

	var typed struct {
		DB struct {
			Code int
		}
	}
	if err := conf.Scan(&typed); err == nil {
		t.Errorf("Scan into int field unexpectedly succeeded with AsString(): %+v", typed)
	}
}

func TestConfigEnvAsStringWatchesLeadingZeroChange(t *testing.T) {
	t.Setenv("GOMICRO_DB_PASSWORD", "0123")
	conf, err := NewConfig()
	if err != nil {
		t.Fatal(err)
	}
	defer conf.Close()

	if err := conf.Load(env.NewSource(env.WithStrippedPrefix("GOMICRO"), env.AsString())); err != nil {
		t.Fatal(err)
	}

	v, err := conf.Get("db", "password")
	if err != nil {
		t.Fatal(err)
	}
	if got := v.String("default"); got != "0123" {
		t.Fatalf("initial password = %q, want %q", got, "0123")
	}

	dbWatch, err := conf.Watch("db")
	if err != nil {
		t.Fatal(err)
	}
	defer dbWatch.Stop()

	pwWatch, err := conf.Watch("db", "password")
	if err != nil {
		t.Fatal(err)
	}
	defer pwWatch.Stop()

	type watchResult struct {
		val reader.Value
		err error
	}
	watchNext := func(w Watcher) <-chan watchResult {
		ch := make(chan watchResult, 1)
		go func() {
			val, err := w.Next()
			ch <- watchResult{val: val, err: err}
		}()
		return ch
	}

	dbCh := watchNext(dbWatch)
	pwCh := watchNext(pwWatch)

	t.Setenv("GOMICRO_DB_PASSWORD", "123")
	time.Sleep(time.Millisecond)
	if err := conf.Sync(); err != nil {
		t.Fatal(err)
	}

	select {
	case res := <-dbCh:
		if res.err != nil {
			t.Fatalf("db watcher Next() failed: %v", res.err)
		}
		if got := res.val.StringMap(nil)["password"]; got != "123" {
			t.Errorf("db watcher StringMap()[password] = %q, want %q", got, "123")
		}
		var db struct {
			Password string
		}
		if err := res.val.Scan(&db); err != nil {
			t.Fatalf("db watcher Scan() failed: %v", err)
		}
		if db.Password != "123" {
			t.Errorf("db watcher Scan().Password = %q, want %q", db.Password, "123")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for db watcher update on 0123 -> 123")
	}

	select {
	case res := <-pwCh:
		if res.err != nil {
			t.Fatalf("password watcher Next() failed: %v", res.err)
		}
		if got := string(res.val.Bytes()); got != "123" {
			t.Errorf("password watcher Bytes() = %q, want %q", got, "123")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for password watcher update on 0123 -> 123")
	}

	v, err = conf.Get("db", "password")
	if err != nil {
		t.Fatal(err)
	}
	if got := v.String("default"); got != "123" {
		t.Errorf("synced password = %q, want %q", got, "123")
	}
}

func TestConfigEnvDefaultTypedBehavior(t *testing.T) {
	t.Setenv("GOMICRO_DB_HOST", "localhost")
	t.Setenv("GOMICRO_DB_PORT", "5432")
	t.Setenv("GOMICRO_DB_CODE", "0123")
	t.Setenv("GOMICRO_DB_SSL", "true")

	conf, err := NewConfig(WithWatcherDisabled())
	if err != nil {
		t.Fatal(err)
	}
	defer conf.Close()

	if err := conf.Load(env.NewSource(env.WithStrippedPrefix("GOMICRO"))); err != nil {
		t.Fatal(err)
	}

	var scanned struct {
		DB struct {
			Host string
			Port int
			Code int
			SSL  bool
		}
	}
	if err := conf.Scan(&scanned); err != nil {
		t.Fatalf("Scan() failed: %v", err)
	}
	if scanned.DB.Host != "localhost" || scanned.DB.Port != 5432 || scanned.DB.Code != 123 || !scanned.DB.SSL {
		t.Fatalf("Scan() = %+v, want Host=localhost Port=5432 Code=123 SSL=true", scanned.DB)
	}

	codeVal, err := conf.Get("db", "code")
	if err != nil {
		t.Fatal(err)
	}
	var code int
	if err := codeVal.Scan(&code); err != nil {
		t.Fatalf("value Scan(&code) failed: %v", err)
	}
	if code != 123 || codeVal.Int(0) != 123 {
		t.Errorf("code = %d, Int() = %d, want 123", code, codeVal.Int(0))
	}

	sslVal, err := conf.Get("db", "ssl")
	if err != nil {
		t.Fatal(err)
	}
	if !sslVal.Bool(false) {
		t.Errorf("ssl Bool() = false, want true")
	}
}

func equalS(t *testing.T, actual, expect string) {
	if actual != expect {
		t.Errorf("Expected %s but got %s", actual, expect)
	}
}

func TestConfigWatcherDirtyOverrite(t *testing.T) {
	n := runtime.GOMAXPROCS(0)
	defer runtime.GOMAXPROCS(n)

	runtime.GOMAXPROCS(1)

	l := 100

	ss := make([]source.Source, l)

	for i := 0; i < l; i++ {
		ss[i] = memory.NewSource(memory.WithJSON([]byte(fmt.Sprintf(`{"key%d": "val%d"}`, i, i))))
	}

	conf, _ := NewConfig()

	for _, s := range ss {
		_ = conf.Load(s)
	}
	runtime.Gosched()

	for i := range ss {
		k := fmt.Sprintf("key%d", i)
		v := fmt.Sprintf("val%d", i)
		cc, err := conf.Get(k)
		if err != nil {
			t.Fatal(err)
		}
		equalS(t, cc.String(""), v)
	}
}
