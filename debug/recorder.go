package debug

import (
	"encoding/json"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Wailscord/app/sdk"
	"github.com/Wailscord/app/sdk/jsonrpc"
)

const (
	recorderCapacity = 1000
	defaultRecent    = 100
	maxPayload       = 256 << 10
)

type Entry struct {
	Seq        uint64          `json:"seq"`
	Kind       string          `json:"kind"`
	Type       string          `json:"type"`
	At         time.Time       `json:"at"`
	GatewaySeq int64           `json:"gatewaySeq,omitempty"`
	Size       int             `json:"size"`
	Truncated  bool            `json:"truncated,omitempty"`
	Error      string          `json:"error,omitempty"`
	Payload    json.RawMessage `json:"payload,omitempty"`
}

type RecentResult struct {
	Capturing bool    `json:"capturing"`
	Capacity  int     `json:"capacity"`
	Entries   []Entry `json:"entries"`
}

type recorder struct {
	mu      sync.Mutex
	enabled bool
	buf     []Entry
	head    int
	size    int
	seq     uint64
}

func newRecorder(capacity int) *recorder { return &recorder{buf: make([]Entry, capacity)} }

func (r *recorder) setEnabled(on bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.enabled = on
	if !on {
		r.clearLocked()
	}
}

func (r *recorder) connection(ev sdk.Event) {
	var c sdk.Connection
	if json.Unmarshal(ev.Payload, &c) == nil && c.State == "logged-out" {
		r.mu.Lock()
		r.clearLocked()
		r.mu.Unlock()
	}
}

func (r *recorder) clearLocked() {
	clear(r.buf)
	r.head, r.size = 0, 0
}

func (r *recorder) record(ev sdk.Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.enabled {
		return
	}
	r.seq++
	e := Entry{Seq: r.seq, At: time.Now()}
	if ev.Topic == sdk.TopicRequest {
		e.Kind = "request"
		e.captureRequest(ev.Payload)
	} else {
		e.Kind, e.Type = "dispatch", strings.TrimPrefix(ev.Topic, sdk.TopicDispatch)
		e.captureDispatch(ev)
	}
	r.buf[r.head] = e
	r.head = (r.head + 1) % len(r.buf)
	r.size = min(r.size+1, len(r.buf))
}

func (e *Entry) captureDispatch(ev sdk.Event) {
	d, ok := ev.Dispatch()
	if !ok {
		e.Error = "invalid dispatch"
		return
	}
	e.GatewaySeq = d.Seq
	e.Size = len(d.Data)
	switch e.Type {
	case "USER_RESTRICTED_SCHEDULE_UPDATE", "BILLING_REFERRAL_TRIAL_OFFER_UPDATE", "USER_CONNECTIONS_UPDATE",
		"LIBRARY_APPLICATION_UPDATE", "CONVERSATION_SUMMARY_UPDATE":
		return
	}
	if e.Size > maxPayload {
		e.Truncated = true
		return
	}
	n, err := parseTree(d.Data)
	if err != nil {
		e.Error = "invalid dispatch data"
		return
	}
	switch e.Type {
	case "USER_NOTE_UPDATE":
		n = n.projectScalars([]string{"id"})
	case "ENTITLEMENT_CREATE", "ENTITLEMENT_UPDATE", "ENTITLEMENT_DELETE":
		n = n.projectScalars([]string{"application_id", "sku_id", "type", "consumed", "deleted"})
	case "GAME_SERVER_CREATE", "GAME_SERVER_UPDATE", "GAME_SERVER_DELETE":
		if server := n.get("game_server"); server != nil {
			n = server
		}
		n = n.projectScalars([]string{"game_id", "sku_id", "status", "players_count", "max_players_count"})
	case "GIFT_CODE_CREATE", "GIFT_CODE_UPDATE", "GIFT_CODE_DELETE":
		n = n.projectScalars([]string{"sku_id", "uses", "max_uses"})
	case "BILLING_POPUP_BRIDGE_CALLBACK":
		n = n.projectScalars([]string{"payment_source_type", "paymentSourceType"})
	case "USER_CONNECTIONS_LINK_CALLBACK", "USER_CONNECTIONS_CALLBACK":
		n = n.projectScalars([]string{"provider"})
	case "USER_APPLICATION_IDENTITY_UPDATE", "USER_APPLICATION_IDENTITY_REMOVE":
		n = n.projectScalars([]string{"application_id"})
	}
	redact(n)
	e.Payload, err = n.MarshalJSON()
	if err != nil {
		e.Error = "cannot encode dispatch data"
	}
}

var keySeparators = strings.NewReplacer("_", "", "-", "")

func privateField(key string) bool {
	key = strings.ToLower(keySeparators.Replace(key))
	switch key {
	case "note", "notes", "usernote", "usernotes", "restrictedschedule", "connectedaccounts",
		"linkedusers", "teenauditlog", "linkcode", "teenrequiresparentalconsent",
		"ageverificationstatus", "agegroup", "dateofbirth", "teenagerange", "teenidentity", "teenuserid", "decidedpassed",
		"verificationwebviewurl", "verificationrequestid", "incodeparameters", "interviewid", "previousinterviewid", "consentid",
		"phone", "storecountry", "giftcode", "giftcodes", "initialgiftcode", "giftcardpin", "promotioncode",
		"entitlement", "entitlements", "paymentid", "paymentsourceid", "subscriptionid", "giftcodebatchid",
		"formresponses", "formfields", "rejectionreason",
		"email", "emaildomain", "schoolemail", "studentemail", "school", "schoolname", "pin", "onetimecode",
		"auth", "cookie", "cookies", "setcookie", "fingerprint", "resumegatewayurl",
		"encryptednonce", "encrypteduserpayload", "nonceproof", "encodedpublickey",
		"secrets", "partyid", "joinurl", "buttonurls", "serverip", "gameserverpanelurl", "gameservers", "gameserver", "providerurl",
		"privatekey", "apikey", "passcode", "backupcodes", "verificationcode", "mfacode",
		"captcha", "captchakey", "captcharqdata", "xcaptchakey", "qr", "qrcode", "qrurl", "qrcodeurl":
		return true
	}
	return strings.HasSuffix(key, "token") || strings.HasSuffix(key, "tokens") ||
		strings.HasSuffix(key, "sessionid") || strings.HasSuffix(key, "sessionidhash") ||
		strings.HasSuffix(key, "authorization") || strings.HasSuffix(key, "ticket") ||
		strings.HasSuffix(key, "password") || strings.HasSuffix(key, "secret")
}

var credentialURL = regexp.MustCompile(`(?i)(discord(?:app)?\.com/(?:ra|gifts|billing/promotions|game-servers/share)/|discord\.gift/|promos\.discord\.gg/|/entitlements/gift-codes/|/(?:webhooks|interactions)/(?:[0-9]+|xxx)/)[^/?#[:space:]]+|/feature/family-center/my-family/[0-9]+/[^/?#[:space:]]+`)

var hubInviteURL = regexp.MustCompile(`(?i)(?:^|[^\w./@-])(?:(?:https?://)?(?:(?:www\.)?discord(?:app)?\.com|(?:canary|ptb)\.discord\.com)/|discord://(?:-?/)?|wailscord://-/|^/)member-verification-for-hub/\d{1,20}/([\w-]{1,128})/?(?:$|[[:space:]?#<>()\[\]{}"'\x60*|~,;:!]|\.(?:$|[^\w-]))`)

var tracedHubInvite = regexp.MustCompile(`^(/member-verification-for-hub/xxx/)[\w-]+(/?)$`)

func redactURLs(text string) string {
	text = credentialURL.ReplaceAllString(text, "${1}[redacted]")
	var out strings.Builder
	for {
		match := hubInviteURL.FindStringSubmatchIndex(text)
		if match == nil {
			if out.Len() == 0 {
				return text
			}
			out.WriteString(text)
			return out.String()
		}
		out.WriteString(text[:match[2]])
		out.WriteString("[redacted]")
		text = text[match[3]:]
	}
}

func redact(n *node) bool {
	changed := false
	switch n.kind {
	case 'o':
		kept := 0
		for i, k := range n.keys {
			if privateField(k) || k == "party" && n.vals[i].get("id").present() {
				changed = true
				continue
			}
			if redact(n.vals[i]) {
				changed = true
			}
			n.keys[kept], n.vals[kept] = k, n.vals[i]
			kept++
		}
		n.keys, n.vals = n.keys[:kept], n.vals[:kept]
	case 'a':
		for _, v := range n.vals {
			if redact(v) {
				changed = true
			}
		}
	case 's':
		if strings.Contains(n.text, "/") {
			text := redactURLs(n.text)
			changed = text != n.text
			n.text = text
		}
	}
	return changed
}

func (e *Entry) captureRequest(raw json.RawMessage) {
	e.Size = len(raw)
	var trace sdk.RequestTrace
	if json.Unmarshal(raw, &trace) != nil {
		e.Error = "invalid request trace"
		return
	}
	trace.Route, _, _ = strings.Cut(trace.Route, "?")
	trace.Route = tracedHubInvite.ReplaceAllString(redactURLs(trace.Route), "${1}[redacted]${2}")
	e.Type = strings.TrimSpace(trace.Method + " " + trace.Route)
	if e.Size > maxPayload {
		e.Truncated = true
		return
	}
	if trace.Error != "" {
		trace.Error = "request failed"
	}
	var err error
	if e.Payload, err = jsonrpc.Marshal(trace); err != nil {
		e.Error = "cannot encode request trace"
	}
}

func (r *recorder) list(limit int, typ string) RecentResult {
	if limit <= 0 {
		limit = defaultRecent
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	res := RecentResult{Capturing: r.enabled, Capacity: len(r.buf), Entries: []Entry{}}
	for i := range r.size {
		e := r.buf[(r.head-1-i+len(r.buf))%len(r.buf)]
		if typ != "" && e.Type != typ && e.Kind != typ && !strings.HasSuffix(e.Type, " "+typ) {
			continue
		}
		res.Entries = append(res.Entries, e)
		if len(res.Entries) == limit {
			break
		}
	}
	return res
}
