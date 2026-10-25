package main

import (
	"errors"
	"flag"
	"testing"
	"time"

	"github.com/rudeops/rudeping/internal/i18n"
)

func TestParse(t *testing.T) {
	if err := i18n.Set("fr"); err != nil {
		t.Fatal(err)
	}
	c, err := parse([]string{"www.example.com", "-c", "5", "-L", "-H", "Authorization: Bearer x", "--json", "-", "-i", "200ms"})
	if err != nil {
		t.Fatal(err)
	}
	if c.target != "https://www.example.com/" || c.count != 5 || !c.follow || c.json != "-" || c.interval != time.Second {
		t.Errorf("config : %+v", c)
	}
	if c.headers.Get("Authorization") != "Bearer x" {
		t.Errorf("en-têtes : %v", c.headers)
	}
	if c, err := parse([]string{"-k", "http://intranet.example.com:8080/sante"}); err != nil || c.target != "http://intranet.example.com:8080/sante" || !c.insecure {
		t.Errorf("http : %+v %v", c, err)
	}
	if c, err := parse([]string{"--demo"}); err != nil || c.target == "" {
		t.Errorf("démo : %+v %v", c, err)
	}
	if _, err := parse([]string{"-h"}); !errors.Is(err, flag.ErrHelp) {
		t.Errorf("aide : %v", err)
	}
	for _, args := range [][]string{
		{},
		{"a.example.com", "b.example.com"},
		{"-4", "-6", "www.example.com"},
		{"-c", "-1", "www.example.com"},
		{"--timeout", "0s", "www.example.com"},
		{"-H", "pas d'en-tête", "www.example.com"},
		{"ftp://www.example.com/"},
		{"https://"},
		{"--inconnue", "www.example.com"},
	} {
		if _, err := parse(args); err == nil {
			t.Errorf("%q : erreur attendue", args)
		}
	}
}
