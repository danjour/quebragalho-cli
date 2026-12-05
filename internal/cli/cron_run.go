package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/cron"
	"github.com/quebragalho-dev/quebragalho-cli/internal/streamjson"
)

type execRunner func(args []string, stdout, stderr io.Writer) int

func cronRun(store *cron.Store, now func() time.Time, args []string, stdout io.Writer, stderr io.Writer, exec execRunner) int {
	once, catchUp := false, false
	var ids []string
	for _, a := range args {
		switch {
		case a == "--once":
			once = true
		case a == "--catch-up":
			catchUp = true
		case strings.HasPrefix(a, "-"):
			fmt.Fprintf(stderr, "Flag desconhecida em cron run: %s\n", a)
			return exitUsage
		default:
			ids = append(ids, a)
		}
	}

	selected := func(j cron.Job) bool {
		if j.Status != cron.StatusActive {
			return false
		}
		if len(ids) == 0 {
			return true
		}
		return contains(ids, j.ID)
	}

	fireDue := func() {
		jobs, err := store.List()
		if err != nil {
			fmt.Fprintln(stderr, "warning:", err.Error())
		}
		for _, j := range jobs {
			if !selected(j) || j.NextRunAt.After(now()) {
				continue
			}
			fireJob(store, now, j, stdout, stderr, exec)
		}
	}

	if once {
		fireDue()
		return exitSuccess
	}

	if !catchUp {
		reconcileOverdue(store, now, ids, stderr)
	}

	ctx, stop := signalContext()
	defer stop()
	fireDue()
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			fmt.Fprintln(stdout, "Agendador de cron parado.")
			return exitSuccess
		case <-ticker.C:
			fireDue()
		}
	}
}

func contains(ss []string, want string) bool {
	for _, s := range ss {
		if s == want {
			return true
		}
	}
	return false
}

func reconcileOverdue(store *cron.Store, now func() time.Time, ids []string, stderr io.Writer) {
	jobs, err := store.List()
	if err != nil {
		fmt.Fprintln(stderr, "warning:", err.Error())
	}
	nowMin := now().Truncate(time.Minute)
	for _, j := range jobs {
		if j.Status != cron.StatusActive {
			continue
		}
		if len(ids) > 0 && !contains(ids, j.ID) {
			continue
		}
		if !j.NextRunAt.Before(nowMin) {
			continue
		}
		if sched, perr := cron.Parse(j.Expr); perr == nil {
			if nxt := sched.Next(now()); !nxt.IsZero() {
				j.NextRunAt = nxt
				if err := store.Update(j); err != nil {
					fmt.Fprintf(stderr, "aviso: não foi possível reagendar %s: %v\n", j.ID, err)
				}
			}
		}
	}
}

func fireJob(store *cron.Store, now func() time.Time, job cron.Job, stdout io.Writer, stderr io.Writer, exec execRunner) {
	fired := now()
	claimed, claimErr := claimFire(store, fired, job.ID)
	if claimErr != nil {
		if errors.Is(claimErr, cron.ErrJobNotFound) {
			return
		}
		fmt.Fprintf(stderr, "aviso: não foi possível reservar a tarefa %s: %v\n", job.ID, claimErr)
		return
	}
	if !claimed {
		return
	}

	args := []string{"exec", "--output-format", "stream-json", "--session-title", "cron:" + job.ID}
	if job.Cwd != "" {
		args = append(args, "--cwd", job.Cwd)
	}
	if job.Model != "" {
		args = append(args, "--model", job.Model)
	}
	args = append(args, "--prompt="+job.Prompt)

	var outBuf, errBuf strings.Builder
	code := exec(args, &outBuf, &errBuf)

	rec := cron.RunRecord{JobID: job.ID, At: fired, ExitCode: code, SessionTitle: "cron:" + job.ID}
	if code != 0 {
		detail := strings.TrimSpace(errBuf.String())
		if streamErr := extractStreamJSONError(outBuf.String()); streamErr != "" {
			detail = streamErr
		}
		rec.Error = cronTruncate(detail, 500)
	}

	job.FireCount++
	if sched, perr := cron.Parse(job.Expr); perr != nil {
		job.Status = cron.StatusPaused
		if rec.Error == "" {
			rec.Error = "invalid schedule; job paused: " + perr.Error()
		}
	} else if nxt := sched.Next(fired.Truncate(time.Minute)); nxt.IsZero() {
		job.Status = cron.StatusPaused
		if rec.Error == "" {
			rec.Error = "schedule no longer fires; job paused"
		}
	} else {
		job.NextRunAt = nxt
	}
	persisted, err := store.Mutate(job.ID, func(current cron.Job, readErr error) (cron.Job, error) {
		if readErr != nil {
			fmt.Fprintf(stderr, "aviso: não foi possível reler a tarefa %s antes de salvar: %v\n", job.ID, readErr)
			return job, nil
		}
		current.FireCount = job.FireCount
		current.NextRunAt = job.NextRunAt
		if current.Status != cron.StatusPaused {
			current.Status = job.Status
		}
		return current, nil
	})
	if errors.Is(err, cron.ErrJobNotFound) {
		fmt.Fprintf(stdout, "executou %s -> saída %d (tarefa removida durante a execução)\n", job.ID, code)
		return
	}
	if aerr := store.AppendRun(job.ID, rec); aerr != nil {
		fmt.Fprintf(stderr, "aviso: falha ao registrar a execução de %s: %v\n", job.ID, aerr)
	}
	if err != nil {
		fmt.Fprintf(stderr, "aviso: falha ao salvar o estado da tarefa %s: %v\n", job.ID, err)
		persisted = job
	}
	fmt.Fprintf(stdout, "executou %s -> saída %d (próxima: %s)\n", job.ID, code, formatCronTime(persisted.NextRunAt))
}

func claimFire(store *cron.Store, fired time.Time, id string) (bool, error) {
	claimed := true
	_, err := store.Mutate(id, func(current cron.Job, readErr error) (cron.Job, error) {
		if readErr != nil {
			return current, readErr
		}
		if current.Status != cron.StatusActive {
			claimed = false
			return current, nil
		}
		if current.NextRunAt.After(fired) {
			claimed = false
			return current, nil
		}
		if sched, perr := cron.Parse(current.Expr); perr == nil {
			if nxt := sched.Next(fired.Truncate(time.Minute)); !nxt.IsZero() {
				current.NextRunAt = nxt
				return current, nil
			}
		}
		current.Status = cron.StatusPaused
		return current, nil
	})
	return claimed, err
}

func cronTruncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return cutRuneBoundary(s, max) + "…"
}

func extractStreamJSONError(output string) string {
	found := ""
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var event struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		}
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			continue
		}
		if event.Type == string(streamjson.EventError) {
			if message := strings.TrimSpace(event.Message); message != "" {
				found = message
			}
		}
	}
	return found
}
