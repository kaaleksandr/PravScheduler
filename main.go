package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/kaaleksandr/PravScheduler/internal/app"
	"github.com/kaaleksandr/PravScheduler/internal/webui"
)

const usage = `PravScheduler — составитель расписания богослужений

  pravscheduler                                    Открыть локальную форму в браузере
  pravscheduler serve [-port 8080] [-no-browser]   Запустить локальную форму
  pravscheduler generate -year 2024 -months 2,3 -out ./расписания -formats docx,xlsx

Для параметров команды используйте -h.
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout, os.Stderr); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	command := "serve"
	if len(args) > 0 {
		command, args = args[0], args[1:]
	}
	generator := app.Generator{}
	switch command {
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return nil
	case "generate":
		flags := flag.NewFlagSet(command, flag.ContinueOnError)
		flags.SetOutput(stderr)
		now := time.Now()
		next := time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, now.Location())
		year := flags.Int("year", next.Year(), "год расписания")
		selection := flags.String("months", strconv.Itoa(int(next.Month())), "номера месяцев через запятую (1–12)")
		dir := flags.String("out", ".", "папка для расписаний")
		formatList := flags.String("formats", "docx,xlsx", "форматы через запятую (docx, xlsx, html, csv)")
		if err := parseFlags(flags, args); err != nil {
			return err
		}
		var months []time.Month
		for _, part := range strings.Split(*selection, ",") {
			n, err := strconv.Atoi(strings.TrimSpace(part))
			if err != nil || n < 1 || n > 12 {
				return fmt.Errorf("некорректный месяц %q, ожидается число от 1 до 12", part)
			}
			months = append(months, time.Month(n))
		}
		formats := strings.Split(*formatList, ",")
		for i, format := range formats {
			formats[i] = strings.ToLower(strings.TrimSpace(format))
		}
		return generator.GenerateFormats(ctx, *year, months, *dir, formats, func(p app.Progress) {
			fmt.Fprintf(stdout, "%3d%%  %s\n", p.Percent, p.Message)
		})
	case "serve":
		flags := flag.NewFlagSet(command, flag.ContinueOnError)
		flags.SetOutput(stderr)
		port := flags.Int("port", 0, "локальный порт (0 — выбрать свободный)")
		noBrowser := flags.Bool("no-browser", false, "вывести адрес формы без открытия браузера")
		if err := parseFlags(flags, args); err != nil {
			return err
		}
		if *port < 0 || *port > 65535 {
			return errors.New("порт должен быть в диапазоне от 0 до 65535")
		}
		dir, err := loadOutputDir()
		if err != nil {
			fmt.Fprintln(stderr, "Не удалось прочитать настройки:", err)
		}
		if dir == "" {
			dir, err = os.Getwd()
			if err != nil {
				return err
			}
		}
		handler, err := webui.New(dir, func(ctx context.Context, year int, months []time.Month, out string, formats []string, progress func(app.Progress)) error {
			if err := generator.GenerateFormats(ctx, year, months, out, formats, progress); err != nil {
				return err
			}
			if err := saveOutputDir(out); err != nil {
				fmt.Fprintln(stderr, "Не удалось сохранить выбранную папку в настройках:", err)
			}
			return nil
		})
		if err != nil {
			return err
		}
		return serve(ctx, handler, *port, !*noBrowser, stdout, stderr)
	default:
		return fmt.Errorf("неизвестная команда %q\n\n%s", command, usage)
	}
}

func parseFlags(flags *flag.FlagSet, args []string) error {
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("лишний аргумент: %q", flags.Arg(0))
	}
	return nil
}

func serve(ctx context.Context, handler http.Handler, port int, openBrowser bool, stdout, stderr io.Writer) error {
	listener, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return err
	}
	server := http.Server{
		Handler:           handler,
		BaseContext:       func(net.Listener) context.Context { return ctx },
		ReadHeaderTimeout: 5 * time.Second,
	}
	result := make(chan error, 1)
	go func() { result <- server.Serve(listener) }()

	address := "http://" + listener.Addr().String() + "/"
	fmt.Fprintln(stdout, "Форма расписания:", address)
	fmt.Fprintln(stdout, "Для завершения нажмите Ctrl+C.")
	if openBrowser {
		go func() {
			command := exec.Command("xdg-open", address)
			if runtime.GOOS == "windows" {
				command = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", address)
			}
			if err := command.Run(); err != nil {
				fmt.Fprintln(stderr, "Откройте адрес формы в браузере вручную:", address)
			}
		}()
	}
	select {
	case err := <-result:
		return err
	case <-ctx.Done():
		timeout, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(timeout)
	}
}
