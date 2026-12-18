package acpagent

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/acpclient"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providercatalog"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providerquota"
)

func FormatLimitResetPT(t time.Time) string {
	return formatLimitResetPT(t)
}

func FormatLimitReset(t time.Time) string {
	return formatLimitReset(t)
}

func IsUsageLimitText(text string) bool {
	lower := strings.ToLower(strings.TrimSpace(text))
	if isUsageLimitMessage(lower) {
		return true
	}
	if strings.Contains(lower, "context") || strings.Contains(lower, "contexto") {
		return false
	}
	return strings.Contains(lower, "limite") && strings.Contains(lower, "atingido")
}

func (p *Provider) limitText(message string) (string, bool) {
	lower := strings.ToLower(strings.TrimSpace(message))
	if !isUsageLimitMessage(lower) {
		return "", false
	}
	fragment, window := limitWindowFromMessage(lower)
	quando := limitFallbackQuando(message)
	if reset, meterWindow := p.quotaResetForLimit(window); !reset.IsZero() {
		quando = formatLimitReset(reset)
		if fragment == "" {
			fragment = limitWindowFragment(meterWindow)
		}
	}
	provider := strings.TrimSpace(p.options.Name)
	if provider == "" {
		provider = strings.TrimSpace(p.options.ProviderID)
	}
	var text string
	switch fragment {
	case "semanal":
		if quando != "" {
			text = i18n.T(i18n.FinalLimitWeeklyReset, provider, quando)
		} else {
			text = i18n.T(i18n.FinalLimitWeekly, provider)
		}
	case "de 5 horas":
		if quando != "" {
			text = i18n.T(i18n.FinalLimitFiveHourReset, provider, quando)
		} else {
			text = i18n.T(i18n.FinalLimitFiveHour, provider)
		}
	default:
		if quando != "" {
			text = i18n.T(i18n.FinalLimitDefaultReset, provider, quando)
		} else {
			text = i18n.T(i18n.FinalLimitDefault, provider)
		}
	}
	return text, true
}

func (p *Provider) isUsageLimitError(err error) bool {
	var rpc *acpclient.Error
	if !errors.As(err, &rpc) {
		return false
	}
	return isUsageLimitMessage(strings.ToLower(strings.TrimSpace(rpc.Message)))
}

func isUsageLimitMessage(lower string) bool {
	if strings.Contains(lower, "context") || strings.Contains(lower, "contexto") || strings.Contains(lower, "rate limit") || strings.Contains(lower, "rate_limit") {
		return false
	}
	if strings.Contains(lower, "hit your") && strings.Contains(lower, "limit") {
		return true
	}
	for _, needle := range []string{"usage limit", "quota exceeded", "insufficient_quota"} {
		if strings.Contains(lower, needle) {
			return true
		}
	}
	return strings.Contains(lower, "limit") && (strings.Contains(lower, "reached") || strings.Contains(lower, "exceeded"))
}

func limitWindowFromMessage(lower string) (string, string) {
	switch {
	case strings.Contains(lower, "weekly") || strings.Contains(lower, "per week") || strings.Contains(lower, "this week"):
		return "semanal", "P7D"
	case strings.Contains(lower, "5 hour") || strings.Contains(lower, "5-hour") || strings.Contains(lower, "five hour") || strings.Contains(lower, "5h "):
		return "de 5 horas", "PT5H"
	case strings.Contains(lower, "daily") || strings.Contains(lower, "per day"):
		return "", "P1D"
	}
	return "", ""
}

func limitWindowFragment(window string) string {
	switch strings.ToUpper(strings.TrimSpace(window)) {
	case "P7D", "P1W":
		return "semanal"
	case "PT5H":
		return "de 5 horas"
	}
	return ""
}

func limitFallbackQuando(message string) string {
	lower := strings.ToLower(message)
	index := strings.Index(lower, "reset")
	if index < 0 {
		return ""
	}
	rest := strings.TrimSpace(message[index+len("reset"):])
	rest = strings.TrimPrefix(rest, "s")
	rest = strings.TrimSpace(rest)
	rest = strings.TrimPrefix(rest, "at ")
	rest = strings.TrimSpace(rest)
	rest = strings.Trim(rest, "·:-–—")
	rest = strings.TrimSpace(rest)
	rest = strings.TrimSuffix(rest, ".")
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return ""
	}
	return i18n.T(i18n.FinalLimitFallbackAt, rest)
}

func formatLimitResetPT(t time.Time) string {
	local := t.Local()
	now := time.Now()
	hm := local.Format("15:04")
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	resetDay := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, local.Location())
	switch diff := int(resetDay.Sub(today).Hours() / 24); diff {
	case 0:
		return "hoje às " + hm
	case 1:
		return "amanhã às " + hm
	}
	return limitWeekdayPT(local.Weekday()) + ", " + local.Format("02/01") + " às " + hm
}

func formatLimitReset(t time.Time) string {
	local := t.Local()
	now := time.Now()
	hm := local.Format("15:04")
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	resetDay := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, local.Location())
	switch diff := int(resetDay.Sub(today).Hours() / 24); diff {
	case 0:
		return i18n.T(i18n.FinalLimitResetToday, hm)
	case 1:
		return i18n.T(i18n.FinalLimitResetTomorrow, hm)
	}
	return i18n.T(i18n.FinalLimitResetWeekday, limitWeekdayName(local.Weekday()), local.Format("02/01"), hm)
}

func limitWeekdayName(day time.Weekday) string {
	switch day {
	case time.Monday:
		return i18n.T(i18n.FinalWeekdayMonday)
	case time.Tuesday:
		return i18n.T(i18n.FinalWeekdayTuesday)
	case time.Wednesday:
		return i18n.T(i18n.FinalWeekdayWednesday)
	case time.Thursday:
		return i18n.T(i18n.FinalWeekdayThursday)
	case time.Friday:
		return i18n.T(i18n.FinalWeekdayFriday)
	case time.Saturday:
		return i18n.T(i18n.FinalWeekdaySaturday)
	default:
		return i18n.T(i18n.FinalWeekdaySunday)
	}
}

func limitWeekdayPT(day time.Weekday) string {
	switch day {
	case time.Monday:
		return "segunda-feira"
	case time.Tuesday:
		return "terça-feira"
	case time.Wednesday:
		return "quarta-feira"
	case time.Thursday:
		return "quinta-feira"
	case time.Friday:
		return "sexta-feira"
	case time.Saturday:
		return "sábado"
	default:
		return "domingo"
	}
}

func (p *Provider) quotaResetForLimit(window string) (time.Time, string) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	var snapshot providerquota.Snapshot
	var err error
	if descriptor, ok := providercatalog.Get(p.options.ProviderID); ok && descriptor.Agent != nil && len(descriptor.Agent.UsageArgs) > 0 && strings.TrimSpace(descriptor.Agent.UsageFormat) != "" {
		snapshot, err = QuotaFromCommand(ctx, p.options, append([]string(nil), descriptor.Agent.UsageArgs...), strings.TrimSpace(descriptor.Agent.UsageFormat))
	} else {
		snapshot, err = QuotaFromACP(ctx, p.options)
	}
	if err != nil {
		return time.Time{}, ""
	}
	now := time.Now()
	want := strings.ToUpper(strings.TrimSpace(window))
	var fallback *providerquota.Meter
	var exhausted *providerquota.Meter
	for poolIndex := range snapshot.Pools {
		for meterIndex := range snapshot.Pools[poolIndex].Meters {
			meter := &snapshot.Pools[poolIndex].Meters[meterIndex]
			if meter.Disabled || meter.ResetsAt.IsZero() || !meter.ResetsAt.Local().After(now) {
				continue
			}
			if want != "" && strings.EqualFold(strings.TrimSpace(meter.Window), want) {
				return meter.ResetsAt, meter.Window
			}
			if exhausted == nil && isExhaustedMeter(meter) {
				exhausted = meter
			}
			if fallback == nil {
				fallback = meter
			}
		}
	}
	if exhausted != nil {
		return exhausted.ResetsAt, exhausted.Window
	}
	if fallback != nil {
		return fallback.ResetsAt, fallback.Window
	}
	return time.Time{}, ""
}

type limitTextFilter struct {
	mu      sync.Mutex
	held    strings.Builder
	holding bool
	seen    bool
}

func (f *limitTextFilter) text(content string, emit func(string)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.holding {
		f.held.WriteString(content)
		if limitOnlyText(f.held.String()) {
			return
		}
		f.emitHeldLocked(emit)
		return
	}
	if f.seen || !limitOnlyText(content) {
		f.seen = true
		emit(content)
		return
	}
	f.holding = true
	f.held.WriteString(content)
}

func (f *limitTextFilter) flush(emit func(string)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.holding {
		f.emitHeldLocked(emit)
	}
}

func (f *limitTextFilter) finish(discard bool, emit func(string)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.holding {
		return
	}
	f.holding = false
	text := f.held.String()
	f.held.Reset()
	if !discard {
		emit(text)
	}
}

func (f *limitTextFilter) emitHeldLocked(emit func(string)) {
	text := f.held.String()
	f.held.Reset()
	f.holding = false
	f.seen = true
	emit(text)
}

var limitMarkers = []string{
	"you've hit your", "you have hit your", "you've reached your", "you have reached your",
	"you've exceeded your", "you have exceeded your", "usage limit", "quota exceeded",
	"insufficient_quota", "limit reached", "limit exceeded", "weekly limit", "session limit",
	"daily limit", "hourly limit", "monthly limit", "5-hour limit", "5 hour limit",
	"limite semanal", "limite de uso", "limite diário", "limite mensal", "limite atingido",
}

var limitTokens = map[string]bool{}

func init() {
	for _, token := range strings.Fields("you you've youve have has had been is are was were the a an this that your yours for of on at in to and or hit hits reached reach reached exceeded exceed limit limits weekly week session daily hourly monthly per day hour hours five 5 5-hour resets reset resetting tomorrow today tonight next am pm utc gmt limite semanal mensal diário diario de uso atingido atingida volta hoje amanhã às as à ao em foi seu sua conta desta horas hora minuto minutos meia-noite monday tuesday wednesday thursday friday saturday sunday segunda-feira terça-feira terca-feira quarta-feira quinta-feira sexta-feira sábado domingo sabado january february march april may june july august september october november december jan fev mar abr mai jun jul ago set out nov dez") {
		limitTokens[token] = true
	}
}

func limitOnlyText(text string) bool {
	lower := strings.ToLower(strings.TrimSpace(strings.ReplaceAll(text, "’", "'")))
	if lower == "" {
		return true
	}
	if len(lower) > 200 {
		return false
	}
	marker := false
	for _, candidate := range limitMarkers {
		if strings.HasPrefix(candidate, lower) || strings.HasPrefix(lower, candidate) {
			marker = true
			break
		}
	}
	if !marker {
		return false
	}
	for _, token := range strings.FieldsFunc(lower, func(r rune) bool {
		return r == ' ' || r == '\t' || r == '\n' || r == '\r'
	}) {
		token = strings.Trim(token, "·.,:;!?()[]\"'")
		if token == "" || strings.Contains(token, "/") || strings.ContainsAny(token, "0123456789") {
			continue
		}
		if limitTokens[token] {
			continue
		}
		prefix := false
		for allowed := range limitTokens {
			if strings.HasPrefix(allowed, token) {
				prefix = true
				break
			}
		}
		if !prefix {
			return false
		}
	}
	return true
}

func isExhaustedMeter(meter *providerquota.Meter) bool {
	if meter == nil {
		return false
	}
	if meter.UsedPercent != nil && *meter.UsedPercent >= 100 {
		return true
	}
	return meter.Remaining != nil && *meter.Remaining == 0
}
