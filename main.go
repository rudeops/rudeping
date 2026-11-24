package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/rudeops/rudeping/internal/demo"
	"github.com/rudeops/rudeping/internal/i18n"
	"github.com/rudeops/rudeping/internal/probe"
	"github.com/rudeops/rudeping/internal/report"
	"github.com/rudeops/rudeping/internal/stats"
	"github.com/rudeops/rudeping/internal/ui"
)

const version = "0.1.1"

type config struct {
	target      string
	interval    time.Duration
	timeout     time.Duration
	count       int
	ipv4, ipv6  bool
	follow      bool
	insecure    bool
	head        bool
	keepalive   bool
	demo        bool
	showVersion bool
	json        string
	headers     http.Header
}

func main() {
	c, err := parse(os.Args[1:])
	switch {
	case errors.Is(err, flag.ErrHelp):
		fmt.Print(i18n.T.Usage)
		return
	case err != nil:
		fmt.Fprintf(os.Stderr, i18n.T.Fatal, err)
		fmt.Fprint(os.Stderr, "\n"+i18n.T.Usage)
		os.Exit(2)
	case c.showVersion:
		fmt.Println("rudeping", version)
		return
	}
	ui.Version = version
	st := stats.New()
	run := c.prober()
	if c.json == "-" {
		os.Exit(stream(c, run, st))
	}
	opts := ui.Options{
		Target:   c.target,
		Interval: c.interval,
		Count:    c.count,
		Demo:     c.demo,
		Follow:   c.follow,
		Insecure: c.insecure,
		Probe:    run,
		Stats:    st,
	}
	var rec *report.Recorder
	if c.json != "" {
		rec = &report.Recorder{Version: version, Target: c.target, Options: c.reportOptions(), Started: time.Now()}
		if err := rec.Open(c.json); err != nil {
			fatal(fmt.Errorf(i18n.T.WriteReport, err))
		}
		opts.OnResult = rec.Add
	}
	p := tea.NewProgram(ui.New(opts), tea.WithAltScreen(), tea.WithoutSignalHandler())
	stop := make(chan os.Signal, 1)
	notify(stop)
	go func() {
		<-stop
		p.Quit()
	}()
	final, err := p.Run()
	if err != nil && !errors.Is(err, tea.ErrProgramKilled) {
		fatal(err)
	}
	fmt.Print(ui.Summary(final))
	if rec != nil {
		if err := rec.Write(st, time.Now()); err != nil {
			fatal(fmt.Errorf(i18n.T.WriteReport, err))
		}
		fmt.Printf(i18n.T.Written, c.json)
	}
	if err != nil {
		fatal(err)
	}
	os.Exit(exitCode(st))
}

func notify(c chan<- os.Signal) {
	for _, s := range []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP} {
		if !signal.Ignored(s) {
			signal.Notify(c, s)
		}
	}
}

func parse(args []string) (config, error) {
	c := config{headers: http.Header{}}
	var raw []string
	fs := flag.NewFlagSet("rudeping", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.DurationVar(&c.interval, "i", time.Second, "")
	fs.IntVar(&c.count, "c", 0, "")
	fs.DurationVar(&c.timeout, "timeout", probe.DefaultTimeout, "")
	fs.BoolVar(&c.ipv4, "4", false, "")
	fs.BoolVar(&c.ipv6, "6", false, "")
	fs.BoolVar(&c.follow, "L", false, "")
	fs.BoolVar(&c.insecure, "k", false, "")
	fs.Func("H", "", func(s string) error { raw = append(raw, s); return nil })
	fs.BoolVar(&c.head, "head", false, "")
	fs.BoolVar(&c.keepalive, "keepalive", false, "")
	fs.StringVar(&c.json, "json", "", "")
	fs.BoolVar(&c.demo, "demo", false, "")
	fs.BoolVar(&c.showVersion, "version", false, "")
	fs.Func("lang", "", i18n.Set)
	var targets []string
	for {
		if err := fs.Parse(args); err != nil {
			return c, err
		}
		if fs.NArg() == 0 {
			break
		}
		targets = append(targets, fs.Arg(0))
		args = fs.Args()[1:]
	}
	t := i18n.T
	switch {
	case c.showVersion:
		return c, nil
	case len(targets) > 1:
		return c, errors.New(t.OneTarget)
	case len(targets) == 0 && !c.demo:
		return c, errors.New(t.NoTarget)
	case c.ipv4 && c.ipv6:
		return c, errors.New(t.BothIP)
	case c.count < 0:
		return c, errors.New(t.BadCount)
	case c.timeout <= 0:
		return c, errors.New(t.BadTimeout)
	}
	for _, h := range raw {
		name, value, ok := strings.Cut(h, ":")
		name = strings.TrimSpace(name)
		if !ok || name == "" || strings.ContainsAny(name, " \t") {
			return c, fmt.Errorf(t.BadHeader, h)
		}
		c.headers.Add(name, strings.TrimSpace(value))
	}
	c.interval = max(c.interval, time.Second)
	c.target = demo.Target
	if len(targets) == 1 {
		target, err := normalize(targets[0])
		if err != nil {
			return c, err
		}
		c.target = target
	}
	return c, nil
}

func normalize(target string) (string, error) {
	if !strings.Contains(target, "://") {
		target = "https://" + target
	}
	u, err := url.Parse(target)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf(i18n.T.BadURL, target)
	}
	if u.Path == "" {
		u.Path = "/"
	}
	return u.String(), nil
}

func (c config) prober() func(int) probe.Result {
	if c.demo {
		return demo.New(time.Now()).Probe
	}
	family := ""
	switch {
	case c.ipv4:
		family = "4"
	case c.ipv6:
		family = "6"
	}
	return probe.New(probe.Config{
		URL:       c.target,
		Head:      c.head,
		Header:    c.headers,
		Timeout:   c.timeout,
		Follow:    c.follow,
		Insecure:  c.insecure,
		KeepAlive: c.keepalive,
		Family:    family,
		UserAgent: "rudeping/" + version,
	}).Run
}

func (c config) reportOptions() report.Options {
	o := report.Options{
		Interval:  c.interval.String(),
		Timeout:   c.timeout.String(),
		Method:    http.MethodGet,
		Follow:    c.follow,
		Insecure:  c.insecure,
		KeepAlive: c.keepalive,
		IP:        "auto",
		Demo:      c.demo,
	}
	if c.head {
		o.Method = http.MethodHead
	}
	switch {
	case c.ipv4:
		o.IP = "4"
	case c.ipv6:
		o.IP = "6"
	}
	for name := range c.headers {
		o.Headers = append(o.Headers, name)
	}
	slices.Sort(o.Headers)
	return o
}

func stream(c config, run func(int) probe.Result, st *stats.Stats) int {
	started := time.Now()
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	stop := make(chan os.Signal, 1)
	notify(stop)
loop:
	for seq := 1; c.count == 0 || seq <= c.count; seq++ {
		begin := time.Now()
		done := make(chan probe.Result, 1)
		go func() { done <- run(seq) }()
		var r probe.Result
		select {
		case r = <-done:
		case <-stop:
			break loop
		}
		st.Add(r)
		p := report.FromResult(r, true)
		p.Type = "probe"
		if err := enc.Encode(p); err != nil {
			return exitCode(st)
		}
		if c.count > 0 && seq == c.count {
			break
		}
		select {
		case <-stop:
			break loop
		case <-time.After(time.Until(begin.Add(c.interval))):
		}
	}
	s := report.SummaryOf(c.target, st, started, time.Now())
	s.Type = "summary"
	enc.Encode(s)
	return exitCode(st)
}

func exitCode(st *stats.Stats) int {
	if st.Sent > st.Failed {
		return 0
	}
	return 1
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, i18n.T.Fatal, err)
	os.Exit(1)
}
