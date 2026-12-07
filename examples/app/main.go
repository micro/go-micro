package main

import (
	"flag"
	"fmt"
	"log"
	"os"
)

func main() {
	demo := flag.Bool("demo", false, "use a scripted model; no AI requests or credentials")
	flag.Parse()
	c := config{Address: "127.0.0.1:8080", Demo: *demo, Provider: os.Getenv("MICRO_AI_PROVIDER"), Model: os.Getenv("MICRO_AI_MODEL"), APIKey: os.Getenv("MICRO_AI_API_KEY"), BaseURL: os.Getenv("MICRO_AI_BASE_URL")}
	if !c.Demo && c.Model == "" {
		log.Fatal("Set MICRO_AI_MODEL and your provider configuration, or run with --demo.")
	}
	if !c.Demo {
		c.Passwords = map[string]string{"alice": os.Getenv("TASKS_ALICE_PASSWORD"), "bob": os.Getenv("TASKS_BOB_PASSWORD")}
	}
	a, err := newApplication(c)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Tasks: http://127.0.0.1:8080 — local two-user prototype; tasks reset on restart")
	if err := a.Run(); err != nil {
		log.Fatal(err)
	}
}
