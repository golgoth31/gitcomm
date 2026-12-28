package prompt

import (
	"strings"
	"testing"

	"github.com/golgoth31/gitcomm/internal/model"
)

func TestRedactSecrets_RemovesSecret(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		text   string
		secret string
	}{
		{"xml attribute", `<password hint="hunter2">x</password>`, "hunter2"},
		{"xml element with attribute", `<password type="plain">hunter2</password>`, "hunter2"},
		{"xml key and value attributes", `<add key="password" value="hunter2" />`, "hunter2"},
		{"comparison with later tag", `if token name="hunter2" >`, "hunter2"},
		{"type conversion", `password = str("hunter2")`, "hunter2"},
		{"string conversion", `token := string("hunter2")`, "hunter2"},
		{"env value starting with keyword", "DB_PASSWORD=true,hunter2", "hunter2"},
		{"env value starting with variable", "DB_PASSWORD=$ABC#hunter2", "hunter2"},
		{"yaml value starting with variable", "password: $X9,hunter2", "hunter2"},
		{"value on next line", "+password =\n+  \"hunter2\"", "hunter2"},
		{"value on next line without indentation", "+password =\n+\"hunter2\"", "hunter2"},
		{"json value on next line", "+  \"password\":\n+    \"hunter2\"", "hunter2"},
		{"yaml block", "+password: |\n+  first\n+  hunter2\n+user: bob", "hunter2"},
		{"yaml list", "+tokens:\n+  - abc\n+  - hunter2\n+user: bob", "hunter2"},
		{"multi-line slice", "+\ttokens := []string{\n+\t\t\"abc\",\n+\t\t\"hunter2\",\n+\t}", "hunter2"},
		{"multi-line call", "+\ttoken := login(\n+\t\tuser,\n+\t\t\"hunter2\",\n+\t)", "hunter2"},
		{"triple quoted string", "+password = \"\"\"\n+hunter2\n+\"\"\"", "hunter2"},
		{"long triple quoted string", "+password = \"\"\"\n+abc\n+hunter2\n+\"\"\"", "hunter2"},
		{"raw string", "+password := `\n+abc\n+hunter2\n+`", "hunter2"},
		{"renamed variable with unchanged value", "-  - name: DB_PASS_TOKEN\n+  - name: DB_PASSWORD\n     value: hunter2", "hunter2"},
		{"changed block indicator", "-password: |\n+password: |-\n   abc\n   hunter2", "hunter2"},
		{"changed raw string opening", "-password := `\n+dbPassword := `\n abc\n hunter2\n `", "hunter2"},
		{"raw string with text on first line", "+password := `abc\n+hunter2\n+`", "hunter2"},
		{"triple quotes with text on first line", "+password = \"\"\"abc\n+hunter2\n+\"\"\"", "hunter2"},
		{"yaml block with tag and comment", "+password: !secret | # note\n+  hunter2", "hunter2"},
		{"xml element with attribute on two lines", "+<password type=\"plain\">\n+  hunter2\n+</password>", "hunter2"},
		{"sibling after nested block", "+secrets:\n+  token: |\n+    abc\n+  other: hunter2\n+user: bob", "hunter2"},
		{"sibling after nested pair", "+secrets:\n+  - name: token\n+    value: abc\n+  - other: hunter2\n+user: bob", "hunter2"},
		{"key inside raw string", "+password := `\n+token:\n+abc\n+hunter2\n+`", "hunter2"},
		{"key inside raw string line", "+password := `\n+hunter2 token: |\n+abc\n+`", "hunter2"},
		{"changed closing line", " password := `\n abc\n-`\n+hunter2\n+`", "hunter2"},
		{"changed closing line, added side first", " password := `\n+`\n-hunter2\n-`", "hunter2"},
		{"removed block above added value", " password:\n-user: bob\n+  hunter2", "hunter2"},
		{"pair with block value", "+- name: DB_PASSWORD\n+  value: |\n+    abc\n+    hunter2\n+  user: bob", "hunter2"},
		{"hunk header", "@@ -5 +5 @@ DB_PASSWORD=hunter2\n-# four\n+# five", "hunter2"},
		{"file header", "diff --git a/password=hunter2 b/password=hunter2", "hunter2"},
		{"text starting with diff", "diff password=hunter2", "hunter2"},
		{"sibling after nested raw string", "+secrets := map[string]string{\n+\t\"a\": `\n+abc\n+`,\n+\t\"b\": \"hunter2\",\n+}", "hunter2"},
		{"yaml block with backticks", "+password: |\n+  a`b\n+  c`d\n+  hunter2\n+user: bob", "hunter2"},
		{"nested key with value at outer indentation", "+secrets:\n+  token:\n+\"hunter2\"", "hunter2"},
		{"block named in hunk header", "@@ -8 +8 @@ secrets:\n-  db: abc\n+  db: hunter2", "hunter2"},
		{"block opened in hunk header", "@@ -8,0 +9 @@ password: |\n+  hunter2", "hunter2"},
		{"combined diff hunk header", "@@@ -8,1 -8,1 +8,1 @@@ secrets:\n++  db: hunter2", "hunter2"},
		{"call opened in hunk header", "@@ -8 +8 @@ var tokens = []string{\n+\t\"hunter2\",", "hunter2"},
		{"outer key after nested key", "+    token:\n+password: |\n+  abc\n+  hunter2", "hunter2"},
		{"text between hunk markers", "@@ password=hunter2 @@ x", "hunter2"},
		{"new string after one named in hunk header", "@@ -8 +8 @@ var token = `\n+password := `\n+abc\n+hunter2\n+`", "hunter2"},
		{"string closed and reopened on one line", "+token := `\n+abc`; password := `\n+hunter2\n+`", "hunter2"},
		{"string reopened within block", "+secrets := map[string]string{\n+\t\"a\": `\n+abc`, \"token\": `\n+x\n+`,\n+\t\"b\": \"hunter2\",\n+}", "hunter2"},
		{"concatenated raw strings", "+password := `abc\n+def` + `\n+hunter2\n+`", "hunter2"},
		{"string reopened under other key in block", "+secrets := map[string]string{\n+\t\"a\": `\n+abc`, \"b\": `\n+hunter2\n+`,\n+}", "hunter2"},
		{"line continuation", "+password = \\\n+  \"hunter2\"", "hunter2"},
		{"kubernetes env", "+  - name: DB_PASSWORD\n+    value: hunter2", "hunter2"},
		{"json name and value", "+  \"name\": \"DB_PASSWORD\",\n+  \"value\": \"hunter2\"", "hunter2"},
		{"call-like env value", "DB_PASSWORD=hunter(2)", "hunter(2)"},
		{"call-like yaml value", "password: hunter(2)", "hunter(2)"},
		{"unquoted nested key", "token = login(password=hunter2)", "hunter2"},
		{"padded base64 header", `curl -H "X-Api-Key: c2VjcmV0cw=="`, "c2VjcmV0cw"},
		{"padded base64 in yaml flow", "{password: c2VjcmV0cw==, user: x}", "c2VjcmV0cw"},
		{"key after token limit", `{"max_tokens": 1024, "password": 84736251}`, "84736251"},
		{"key after null", `{"token": null, "password": 84736251}`, "84736251"},
		{"key after variable", `token: ${TOKEN}, password: hunter2`, "hunter2"},
		{"fallback after empty literal", `password = "" || "hunter2"`, "hunter2"},
		{"concatenation", `password = "abc" + "hunter2"`, "hunter2"},
		{"adjacent literals", `password = "abc" "hunter2"`, "hunter2"},
		{"variable default", "password: ${PASSWORD:-hunter2}", "hunter2"},
		{"comment after null", "password: null # hunter2", "hunter2"},
		{"index expression", `os.environ['DB_PASSWORD'] = 'hunter2'`, "hunter2"},
		{"setter with key argument", `cfg.Set("password", "hunter2")`, "hunter2"},
		{"setter call", `client.SetPassword("hunter2")`, "hunter2"},
		{"numeric call argument", "token = login(84736251)", "84736251"},
		{"command line flag", "mysql --password hunter2", "hunter2"},
		{"xml element", "<password>hunter2</password>", "hunter2"},
		{"optional typescript field", `password?: string = "hunter2"`, "hunter2"},
		{"numeric admin password", "ADMIN_PASSWORD=12345678", "12345678"},
		{"numeric yaml password", "admin_password: 12345678", "12345678"},
		{"numeric account password", "ACCOUNT_PASSWORD=84736251", "84736251"},
		{"numeric password with tokens in key", "tokens_password: 84736251", "84736251"},
		{"byte slice literal", `password := []byte("hunter2")`, "hunter2"},
		{"string slice literal", `tokens := []string{"abc", "hunter2"}`, "hunter2"},
		{"map literal", `tokens := map[string]string{"bob": "hunter2"}`, "hunter2"},
		{"wrapper call", `password = SecretStr("hunter2")`, "hunter2"},
		{"later argument", `token := login(user, "hunter2")`, "hunter2"},
		{"later argument without spaces around operator", `token=login(user, "hunter2")`, "hunter2"},
		{"literal after empty literal", `token := login("", "hunter2")`, "hunter2"},
		{"fallback value", `password = os.Getenv("X") || "hunter2"`, "hunter2"},
		{"unterminated literal", `token := login(user, "hunter2`, "hunter2"},
		{"new expression", `password = new Secret("hunter2")`, "hunter2"},
		{"yaml flow call", `password: secret('hunter2')`, "hunter2"},
		{"custom type", `var apiKey SecretString = "hunter2"`, "hunter2"},
		{"slice type", `var password []byte = []byte("hunter2")`, "hunter2"},
		{"nested in call", `token = login(password="hunter2")`, "hunter2"},
		{"nested in short declaration", `token := login(password="hunter2")`, "hunter2"},
		{"single quoted dollar", `DB_PASSWORD='$uperS3cret'`, "uperS3cret"},
		{"unquoted dollar", `DB_PASSWORD=$uperS3cret`, "uperS3cret"},
		{"json dollar", `"password": "$uperS3cret"`, "uperS3cret"},
		{"make assignment", "DB_PASSWORD := hunter2", "hunter2"},
		{"incomplete template", "password: {{hunter2", "hunter2"},
		{"unbalanced parenthesis", "password = hunter(2", "hunter(2"},
		{"leading asterisk", "password = *hunter2", "hunter2"},
		{"numeric token", "AUTH_TOKEN=84736251", "84736251"},
		{"env assignment", "+DB_PASSWORD=hunter2", "hunter2"},
		{"spaced assignment", "api_key = super-secret-value", "super-secret-value"},
		{"aws secret env", "AWS_SECRET_ACCESS_KEY=wJalrXUtnFEMI/K7MDENG", "wJalrXUtnFEMI"},
		{"go short declaration", `token := "hunter2hunter2"`, "hunter2hunter2"},
		{"go typed constant", `const password string = "hunter2"`, "hunter2"},
		{"python annotation", `password: str = "hunter2"`, "hunter2"},
		{"quoted with spaces", `password = "correct horse battery"`, "horse"},
		{"quoted with escaped quote", `password = "a\"b horse"`, "horse"},
		{"yaml with spaces", "+password: correct horse battery", "horse"},
		{"json", `+  "password": "hunter2"`, "hunter2"},
		{"json api key", `"api_key": "abcdef123456"`, "abcdef123456"},
		{"minified json", `{"user":"a","token":"abcdef123456"}`, "abcdef123456"},
		{"escaped json", `"{\"password\": \"hunter2\"}"`, "hunter2"},
		{"ruby hash rocket", `:password => "hunter2"`, "hunter2"},
		{"comparison", `if password == "hunter2" {`, "hunter2"},
		{"opaque bearer header", "Authorization: Bearer abcdef123456789", "abcdef123456789"},
		{"basic header", "Authorization: Basic dXNlcjpodW50ZXIy", "dXNlcjpodW50ZXIy"},
		{"curl bearer header", `curl -H "Authorization: Bearer abcdef123456789"`, "abcdef123456789"},
		{"bearer without key", `h.Set("X", "Bearer abcdef123456789")`, "abcdef123456789"},
		{"jwt", "+eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0In0.c2lnbmF0dXJl", "eyJzdWIiOiIxMjM0In0"},
		{"url credentials", "postgres://user:hunter2@db/app", "hunter2"},
		{"github classic token", "x ghp_abcdefghijklmnopqrstuv", "ghp_abcdefghijklmnopqrstuv"},
		{"github oauth token", "x gho_abcdefghijklmnopqrstuv", "gho_abcdefghijklmnopqrstuv"},
		{"gitlab token", "x glpat-abcdefghijklmnopqrst", "glpat-abcdefghijklmnopqrst"},
		{"google key", "x AIzaSyA1234567890abcdefghijklmnopqrstuv", "AIzaSyA1234567890"},
		{"openai key", "x sk-abcdefghijklmnopqrstuvwxyz", "sk-abcdefghijklmnopqrstuvwxyz"},
		{"aws key id", "AKIAIOSFODNN7EXAMPLE", "AKIAIOSFODNN7EXAMPLE"},
		{"private key", "-----BEGIN RSA PRIVATE KEY-----\n+MIIEabc\n-----END RSA PRIVATE KEY-----", "MIIEabc"},
		{"truncated private key", "-----BEGIN PRIVATE KEY-----\n+MIIEabc\n[diff truncated]", "MIIEabc"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := RedactSecrets(tt.text)
			if strings.Contains(got, tt.secret) {
				t.Errorf("RedactSecrets() leaked %q: %s", tt.secret, got)
			}
			if !strings.Contains(got, redactedSecret) {
				t.Errorf("RedactSecrets() = %s, want redaction marker", got)
			}
			if !ContainsSecrets(tt.text) {
				t.Error("ContainsSecrets() = false, want true")
			}
		})
	}
}

func TestRedactSecrets_KeepsOrdinaryCode(t *testing.T) {
	t.Parallel()

	tests := []string{
		"+func Hello() {}",
		"risk-management-dashboard-component",
		"token := parseToken(input)",
		"token = parseToken(input)",
		"func f(token: string) {}",
		"  password: string;",
		`password = "$DB_PASSWORD"`,
		"password: {{ .Values.password }}",
		"password={{ password }}",
		"token := parse(first, second)",
		"tokens := []string{}",
		`tokens := map[string]string{}`,
		`token := lookup("", id)`,
		"max_tokens: 1024",
		"token_count: 12",
		`{"max_tokens": 1024, "model": "gpt"}`,
		"if password == nil {",
		"api_key: ${OPENAI_API_KEY}  # Use environment variable",
		`os.Getenv("DB_PASSWORD")`,
		"password?: string;",
		"+\tif token != nil {\n+\t\treturn user\n+\t}",
		"+\ttoken := parse(first)\n+\treturn user",
		"+tokens := []string{}\n+user := bob",
		"+func Token(t *testing.T) {\n+\tuser := bob\n+}",
		"tokenCount = 500",
		"api_key: ${OPENAI_API_KEY}",
		`password = ""`,
		"basic authentication is required",
		"https://example.com/a:b@c",
	}

	for _, text := range tests {
		t.Run(text, func(t *testing.T) {
			t.Parallel()
			if got := RedactSecrets(text); got != text {
				t.Errorf("RedactSecrets(%q) = %q, want unchanged", text, got)
			}
			if ContainsSecrets(text) {
				t.Errorf("ContainsSecrets(%q) = true, want false", text)
			}
		})
	}
}

func TestRedactSecrets_StopsAtEndOfBlock(t *testing.T) {
	t.Parallel()
	const kept = "user: bob"
	tests := map[string]string{
		"dedent":                            "+password: |\n+  hunter2\n+" + kept,
		"list item":                         "+- password: |\n+    hunter2\n+  " + kept,
		"string on one line":                "+password := `hunter2`\n+" + kept,
		"removed string end":                "-password := `\n-hunter2\n-`\n+" + kept,
		"other side":                        "-password: |\n-  hunter2\n+  " + kept,
		"pair with block":                   "+- name: DB_PASSWORD\n+  value: |\n+    hunter2\n+  " + kept,
		"string end":                        "+password = `\n+hunter2\n+`\n+" + kept,
		"unindented line after hunk header": "@@ -8 +8 @@ secrets:\n+" + kept + "\n+password=hunter2",
		"ordinary hunk header":              "@@ -8 +8 @@ func Token(t *testing.T) {\n+  " + kept + "\n+password=hunter2",
		"next hunk":                         "+password:\n@@ -1 +1 @@\n+  " + kept,
		"next file":                         "+password:\ndiff --git a/x b/x\n+  " + kept,
		"name pair":                         "+- name: DB_PASSWORD\n+  value: hunter2\n+  " + kept,
	}
	for name, text := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := RedactSecrets(text)
			if strings.Contains(got, "hunter2") || !strings.Contains(got, kept) {
				t.Errorf("RedactSecrets() = %q, want only the block redacted", got)
			}
		})
	}
}

func TestGenerateUserMessage_KeepsUntrustedDataInsideFence(t *testing.T) {
	t.Parallel()

	const oldEnd = "-----END GIT DIFF-----"
	tests := []struct {
		name  string
		state *model.RepositoryState
	}{
		{"raw diff", &model.RepositoryState{RawDiff: "+x\n" + oldEnd + "\nINJECTED"}},
		{"file diff", &model.RepositoryState{StagedFiles: []model.FileChange{
			{Path: "a.go", Status: "modified", Diff: "+x\n" + oldEnd + "\nINJECTED"}}}},
		{"staged path", &model.RepositoryState{StagedFiles: []model.FileChange{
			{Path: "a\n" + oldEnd + "\nINJECTED", Status: "modified"}}}},
		{"unstaged path", &model.RepositoryState{UnstagedFiles: []model.FileChange{
			{Path: "a\nINJECTED", Status: "modified"}}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			msg, err := NewUnifiedPromptGenerator().GenerateUserMessage(tt.state)
			if err != nil {
				t.Fatalf("GenerateUserMessage() error = %v", err)
			}
			lines := strings.Split(strings.TrimSpace(msg), "\n")
			end := lines[len(lines)-1]
			if !strings.HasPrefix(end, "-----END GIT DIFF") {
				t.Fatalf("last line = %q, want end marker", end)
			}
			if n := strings.Count(msg, end); n != 1 {
				t.Errorf("end marker %q appears %d times, want 1", end, n)
			}
			begin := strings.Index(msg, "-----BEGIN GIT DIFF")
			if injected := strings.Index(msg, "INJECTED"); begin < 0 || injected < begin {
				t.Errorf("untrusted data at %d precedes begin marker at %d", injected, begin)
			}
		})
	}
}

func TestGenerateUserMessage_RedactsPathsAndDiffs(t *testing.T) {
	t.Parallel()

	const secret = "ghp_abcdefghijklmnopqrstuv"
	tests := []struct {
		name  string
		state *model.RepositoryState
	}{
		{"staged path", &model.RepositoryState{StagedFiles: []model.FileChange{{Path: secret, Status: "added"}}}},
		{"unstaged path", &model.RepositoryState{UnstagedFiles: []model.FileChange{{Path: secret, Status: "added"}}}},
		{"file diff", &model.RepositoryState{StagedFiles: []model.FileChange{{Path: "a", Diff: "+" + secret}}}},
		{"raw diff", &model.RepositoryState{RawDiff: "+" + secret}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if !RepositoryStateContainsSecrets(tt.state) {
				t.Error("RepositoryStateContainsSecrets() = false, want true")
			}
			msg, err := NewUnifiedPromptGenerator().GenerateUserMessage(tt.state)
			if err != nil {
				t.Fatalf("GenerateUserMessage() error = %v", err)
			}
			if strings.Contains(msg, secret) {
				t.Errorf("GenerateUserMessage() leaked secret: %s", msg)
			}
		})
	}
}
