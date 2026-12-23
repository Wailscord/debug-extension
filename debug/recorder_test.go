package debug

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Wailscord/app/sdk"
)

func TestCaptureReady(t *testing.T) {
	const data = `{
		"auth_token":"private", "analytics_token":"private", "qos_token":"private",
		"session_id":"private", "static_client_session_id":"private", "auth_session_id_hash":"private",
		"resume_gateway_url":"private", "auth":{"value":"private"},
		"notes":{"456":"private"}, "userNotes":[{"id":"456","note":"private"}],
		"connected_accounts":[{"type":"twitch","name":"private","integrations":[{"id":"private"}]}],
		"entitlements":[{"id":"private"}],"payment_id":"private","paymentSourceId":"private","subscription-id":"private","giftCodeBatchId":"private",
		"linked_users":[{"user_id":"private"}], "teenAuditLog":{"total_spend":"private"},
		"user":{"id":"175928847299117063","flags":1152921504606846977,
			"date_of_birth":"private","dateOfBirth":"private","phone":"private","age_group":"private",
			"verificationWebviewURL":"private","verification_request_id":"private","incode_parameters":{"unknown":"private"},
			"interview_id":"private","previousInterviewId":"private","consent-id":"private","decided_passed":false,
			"teen_user_id":"private","teenIdentity":{"id":"private"},"teen_age_range":"private",
			"linkedUsers":[{"user_id":"private"}], "link_code":"private",
			"restricted_schedule":{"rules":[{"rule_id":"private-downtime","start_time":{"hours":22,"minutes":0}}]},
			"restrictedSchedule":{"rules":[{"label":"private bedtime"}]}},
		"sessions":[{"sessionId":"private","status":"online"}],
		"nested":[[{"AUTH-TOKEN":"private","ticket":"private","password":"private",
			"x-discord-mfa-authorization":"private","cookie":["private"],"clientSecret":"private",
			"fingerprint":"private","encrypted_user_payload":"private","encrypted_nonce":"private",
			"qrCode":"private","to\u006ben":"private","id":18446744073709551615}]]
	}`
	r := newRecorder(1)
	r.setEnabled(true)
	recordDispatch(r, "READY", 9, data)
	entries := r.list(1, "READY").Entries
	if len(entries) != 1 || entries[0].GatewaySeq != 9 || entries[0].Size != len(data) {
		t.Fatalf("READY metadata = %+v", entries)
	}
	const want = `{"user":{"id":"175928847299117063","flags":1152921504606846977},"sessions":[{"status":"online"}],"nested":[[{"id":18446744073709551615}]]}`
	if got := string(entries[0].Payload); got != want {
		t.Errorf("READY = %s; want %s", got, want)
	}
}

func TestCaptureEntitlementChanges(t *testing.T) {
	const raw = `{"id":"private","application_id":"42","sku_id":"9","type":1,"consumed":false,"deleted":false,"gift_code":"private","user_id":"private","payment":{"id":"private"}}`
	for _, name := range []string{"ENTITLEMENT_CREATE", "ENTITLEMENT_UPDATE", "ENTITLEMENT_DELETE"} {
		entry := captured(name, 0, raw)
		if string(entry.Payload) != `{"application_id":"42","sku_id":"9","type":1,"consumed":false,"deleted":false}` {
			t.Fatalf("unsafe %s diagnostics: %s", name, entry.Payload)
		}
	}
}

func TestCapturePrivateDispatchMetadata(t *testing.T) {
	for name, raw := range map[string]string{
		"BILLING_REFERRAL_TRIAL_OFFER_UPDATE": `{"user_trial_offer_id":"1","recipient_id":"2"}`,
		"USER_RESTRICTED_SCHEDULE_UPDATE":     `{"userId":"1","restrictedSchedule":null,"extra":"private"}`,
		"USER_CONNECTIONS_UPDATE":             `{"id":"1","type":"twitch","name":"private"}`,
		"LIBRARY_APPLICATION_UPDATE":          `{"application":{"id":"10"},"branch":{"name":"private"},"entitlements":[{"gifter_user_id":"11"}]}`,
		"CONVERSATION_SUMMARY_UPDATE":         `{"channel_id":"1","guild_id":"2","summaries":[{"topic":"private","summ_short":"private","people":["3"]}],"extra":"private"}`,
	} {
		entry := captured(name, 9, raw)
		if len(entry.Payload) != 0 || entry.GatewaySeq != 9 || entry.Size != len(raw) {
			t.Fatalf("expected only dispatch metadata for %s", name)
		}
	}
}

func TestCaptureGiftCredentials(t *testing.T) {
	r := newRecorder(3)
	r.setEnabled(true)
	const data = `{"code":"private","sku_id":"1","user":{"id":"private"},"uses":0}`
	recordDispatch(r, "GIFT_CODE_CREATE", 0, data)
	recordDispatch(r, "USER_UPDATE", 0, `{
		"id":"2","giftSubscription":{"initialGiftCode":"private"},"age_verification_status":4,"store_country":{"country":"private"},
		"bio":"https://discord.gift/private https://discord.com/gifts/private https://promos.discord.gg/private"}`)
	recordRequest(r, sdk.RequestTrace{Method: "POST", Route: "/entitlements/gift-codes/private/redeem"})
	got := r.list(0, "").Entries
	if len(got) != 3 || string(got[2].Payload) != `{"sku_id":"1","uses":0}` {
		t.Fatalf("incorrect gift projection: %+v", got)
	}
	b, err := json.Marshal(got)
	if err != nil || strings.Contains(string(b), "private") || strings.Contains(string(b), "age_verification_status") {
		t.Fatal("debug log retained a credential or private account data")
	}
}

func TestCaptureOwnedGameServer(t *testing.T) {
	r := newRecorder(3)
	r.setEnabled(true)
	for _, event := range []string{"CREATE", "UPDATE", "DELETE"} {
		recordDispatch(r, "GAME_SERVER_"+event, 0, `{"game_server":{
			"game_id":"14","sku_id":"19","status":"sleeping","ip":"private","port":"1234",
			"name":"private","provider_url":"private","game_config":{"unrecognized":"private"}}}`)
	}
	entries := r.list(0, "").Entries
	if len(entries) != 3 {
		t.Fatal("missing game server dispatches")
	}
	for _, entry := range entries {
		if string(entry.Payload) != `{"game_id":"14","sku_id":"19","status":"sleeping"}` {
			t.Fatal("private server details exposed or game status omitted")
		}
	}
}

func TestCaptureGameServerShare(t *testing.T) {
	r := newRecorder(1)
	r.setEnabled(true)
	recordDispatch(r, "MESSAGE_CREATE", 0, `{
		"content":"Meet here https://canary.discord.com/game-servers/share/private then play",
		"server_ip":"private", "gameServerPanelUrl":"private"}`)
	got := r.list(0, "").Entries
	if len(got) != 1 || string(got[0].Payload) != `{"content":"Meet here https://canary.discord.com/game-servers/share/[redacted] then play"}` {
		t.Fatal("game server access details retained or unrelated message text lost")
	}
}

func TestCaptureStudentHubPrivacy(t *testing.T) {
	r := newRecorder(2)
	r.setEnabled(true)
	recordDispatch(r, "USER_UPDATE", 0, `{
		"id":"2","email":"private","schoolEmail":"private","school_name":"private",
		"nested":[{"school":"private","email_domain":"private","PIN":"private","oneTimeCode":"private","verification-code":"private"}]}`)
	const path = "/guilds/automations/email-domain-lookup/verify-code"
	recordRequest(r, map[string]any{
		"method": "POST", "route": path, "error": "private",
		"body": map[string]string{"email": "private", "code": "private"},
	})
	got := r.list(0, "").Entries
	if len(got) != 2 || string(got[1].Payload) != `{"id":"2","nested":[{}]}` ||
		got[0].Type != "POST "+path || strings.Contains(string(got[0].Payload), "private") {
		t.Fatalf("recorded student hub data: %+v", got)
	}
}

func TestCaptureHubInvites(t *testing.T) {
	r := newRecorder(3)
	r.setEnabled(true)
	const data = `{"content":"Join https://canary.discord.com/member-verification-for-hub/123/AbC_9-X discord:///member-verification-for-hub/2/AbC_9-X!","embeds":[{"url":"wailscord://-/member-verification-for-hub/3/AbC_9-X"}]}`
	recordDispatch(r, "MESSAGE_CREATE", 0, data)
	for _, path := range []string{"/member-verification-for-hub/123/AbC_9-X?from=school", "/member-verification-for-hub/xxx/AbC_xxx-X"} {
		recordRequest(r, sdk.RequestTrace{Method: "GET", Route: path})
	}
	got := r.list(0, "").Entries
	if len(got) != 3 || string(got[2].Payload) != strings.ReplaceAll(data, "AbC_9-X", "[redacted]") {
		t.Fatalf("incorrect hub invite projection: %+v", got)
	}
	for i, guild := range []string{"xxx", "123"} {
		want := "/member-verification-for-hub/" + guild + "/[redacted]"
		if got[i].Type != "GET "+want || !strings.Contains(string(got[i].Payload), want) || strings.Contains(string(got[i].Payload), "AbC_") {
			t.Errorf("hub request = %s %s", got[i].Type, got[i].Payload)
		}
	}
}

func TestCapturePrivateNotes(t *testing.T) {
	r := newRecorder(2)
	r.setEnabled(true)
	recordDispatch(r, "USER_NOTE_UPDATE", 87, `{"id":"456","note":"private","extra":"private"}`)
	recordDispatch(r, "RELATIONSHIP_ADD", 0, `{"id":"789","user":{"id":"789","user_note":"private"},"no\u0074e":"private","type":1}`)
	got := r.list(0, "").Entries
	if len(got) != 2 || string(got[0].Payload) != `{"id":"789","user":{"id":"789"},"type":1}` ||
		string(got[1].Payload) != `{"id":"456"}` || got[1].GatewaySeq != 87 {
		t.Fatalf("recorded notes = %+v", got)
	}
}

func TestCaptureJoinRequests(t *testing.T) {
	r := newRecorder(2)
	r.setEnabled(true)
	recordDispatch(r, "GUILD_JOIN_REQUEST_UPDATE", 91, `{"guild_id":"100","request":{
			"join_request_id":"301","form_responses":[{"response":"private answer"}],
			"rejection_reason":"private reason","application_status":"REJECTED"}}`)
	recordDispatch(r, "READY", 0, `{
		"guild_join_requests":[{"user_id":"2","formResponses":["private"],"rejectionReason":"private"}],
		"guilds":[{"id":"100","form":{"version":"1","form_fi\u0065lds":[{"response":"private"}]}}],
		"nested":[{"FORM-FIELDS":[{"response":true}],"response":"unrelated"}]}`)
	got := r.list(0, "").Entries
	const ready = `{"guild_join_requests":[{"user_id":"2"}],"guilds":[{"id":"100","form":{"version":"1"}}],"nested":[{"response":"unrelated"}]}`
	const update = `{"guild_id":"100","request":{"join_request_id":"301","application_status":"REJECTED"}}`
	if len(got) != 2 || string(got[0].Payload) != ready || string(got[1].Payload) != update || got[1].GatewaySeq != 91 {
		t.Fatalf("recorded applications = %+v", got)
	}
}

func TestCaptureBillingPopup(t *testing.T) {
	const data = `{"payment_source_type":2,"state":"private-state","path":"/success",
		"query":{"nonce":"private-provider-nonce","payload":"{\"opaque\":\"private-authorization\"}"},
		"unexpected":"private-provider-data"}`
	r := newRecorder(1)
	r.setEnabled(true)
	recordDispatch(r, "BILLING_POPUP_BRIDGE_CALLBACK", 92, data)
	entry := r.list(1, "BILLING_POPUP_BRIDGE_CALLBACK").Entries[0]
	if entry.GatewaySeq != 92 || string(entry.Payload) != `{"payment_source_type":2}` {
		t.Fatalf("recorded billing callback = %+v", entry)
	}
}

func TestCaptureConnectionCallback(t *testing.T) {
	const data = `{"provider":"xbox","callback_code":"private-code","callback_state":"private-state",
		"code":"private-code","state":"private-state","openid_params":{"token":"private-token"},
		"callbackCode":"private-camel-code","callbackState":"private-camel-state","unexpected":"private-provider-data"}`
	r := newRecorder(1)
	r.setEnabled(true)
	for _, name := range []string{"USER_CONNECTIONS_LINK_CALLBACK", "USER_CONNECTIONS_CALLBACK"} {
		recordDispatch(r, name, 93, data)
		entry := r.list(1, name).Entries[0]
		if entry.GatewaySeq != 93 || string(entry.Payload) != `{"provider":"xbox"}` {
			t.Fatalf("recorded connection callback = %+v", entry)
		}
	}
}

func TestCaptureGameInvitation(t *testing.T) {
	r := newRecorder(1)
	r.setEnabled(true)
	const data = `{"activity":{"type":1,"partyId":"private","secrets":{"join":"private"},"activity_session_id":"private",
		"party":{"id":"private"},"metadata":{"button_urls":["private"]},"join_url":"private"}}`
	recordDispatch(r, "MESSAGE_CREATE", 0, data)
	got := r.list(0, "").Entries
	if len(got) != 1 || string(got[0].Payload) != `{"activity":{"type":1,"metadata":{}}}` {
		t.Fatalf("unexpected invitation capture: %+v", got)
	}
}

func TestCapturePrivateGameIdentity(t *testing.T) {
	const data = `{"user_id":"10","application_id":"123","username":"player","metadata":{"account":"private"},"avatar_hash":"private"}`
	for _, name := range []string{"USER_APPLICATION_IDENTITY_UPDATE", "USER_APPLICATION_IDENTITY_REMOVE"} {
		entry := captured(name, 0, data)
		if string(entry.Payload) != `{"application_id":"123"}` {
			t.Fatalf("recorded game identity = %s", entry.Payload)
		}
	}
}

func TestCaptureMessageAndRequest(t *testing.T) {
	r := newRecorder(3)
	r.setEnabled(true)
	recordDispatch(r, "MESSAGE_CREATE", 42, `{"content":"token: hello <@123> https://discord.com/ra/private more text",
		"nonce":"1234","author":{"id":"456"},"webhook_id":"789","access_token":"private"}`)
	recordRequest(r, sdk.RequestTrace{
		Method: "POST", Route: "/webhooks/xxx/private/messages/xxx?key=private", Status: 401,
		Duration: int64(time.Second), Error: "unauthorized: private",
	})
	recordRequest(r, map[string]any{
		"method": "GET", "route": "/users/@me?token=private", "headers": map[string]string{"Authorization": "private"},
	})
	all := r.list(0, "")
	b, err := json.Marshal(all)
	if err != nil {
		t.Fatal(err)
	}
	if len(all.Entries) != 3 || strings.Contains(string(b), "private") {
		t.Fatalf("recent = %s", b)
	}
	const want = `{"content":"token: hello <@123> https://discord.com/ra/[redacted] more text","nonce":"1234","author":{"id":"456"},"webhook_id":"789"}`
	if msg := all.Entries[2]; msg.GatewaySeq != 42 || string(msg.Payload) != want {
		t.Errorf("message = %s (seq %d); want %s (seq 42)", msg.Payload, msg.GatewaySeq, want)
	}
	if all.Entries[0].Type != "GET /users/@me" || all.Entries[1].Type != "POST /webhooks/xxx/[redacted]/messages/xxx" {
		t.Errorf("request types = %q, %q", all.Entries[0].Type, all.Entries[1].Type)
	}
	var trace sdk.RequestTrace
	if err := json.Unmarshal(all.Entries[1].Payload, &trace); err != nil {
		t.Fatal(err)
	}
	if trace.Status != 401 || trace.Duration != int64(time.Second) || trace.Error == "" {
		t.Errorf("trace metadata = %+v", trace)
	}
}

func TestCaptureInvalidAndOversizedDispatch(t *testing.T) {
	r := newRecorder(2)
	r.setEnabled(true)
	for _, data := range []string{`{"token":"private"} "private"`, `{"token":"` + strings.Repeat("x", maxPayload) + `"}`} {
		recordDispatch(r, "READY", 0, data)
	}
	entries := r.list(0, "").Entries
	if len(entries) != 2 || !entries[0].Truncated || entries[0].Size <= maxPayload || entries[0].Payload != nil {
		t.Fatalf("oversized dispatch = %+v", entries)
	}
	if e := entries[1]; e.Payload != nil || e.Error == "" || strings.Contains(e.Error, "private") {
		t.Errorf("invalid dispatch retained data: %+v", e)
	}
}
