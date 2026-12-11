package verify

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFixMarkdownLine_KoreanCommonMarkCases(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "trailing_english_paren",
			in:   "민감 정보를 보호하기 위해 **저장 시 암호화(Encryption at Rest)**가 필수입니다.",
			want: "민감 정보를 보호하기 위해 **저장 시 암호화**(Encryption at Rest)가 필수입니다.",
		},
		{
			name: "quoted_phrase",
			in:   `이 저장소는 **"데이터 종류 + 소유자 식별자"**를 콜론으로 묶습니다.`,
			want: `이 저장소는 "**데이터 종류 + 소유자 식별자**"를 콜론으로 묶습니다.`,
		},
		{
			name: "bold_inline_code",
			in:   "토큰 검증은 **`VerifyJWT`**가 담당합니다.",
			want: "토큰 검증은 `VerifyJWT`가 담당합니다.",
		},
		{
			name: "bold_text_with_trailing_code",
			in:   "핵심 함수인 **서명 검증 `VerifyJWT`**가 실행됩니다.",
			want: "핵심 함수인 **서명 검증** `VerifyJWT`가 실행됩니다.",
		},
		{
			name: "already_valid_untouched",
			in:   "이미 정상적인 **대칭키 암호화**는 그대로 둡니다.",
			want: "이미 정상적인 **대칭키 암호화**는 그대로 둡니다.",
		},
		{
			name: "multiple_on_one_line",
			in:   "**AEAD(인증된 암호화)**와 **Nonce(난수)**를 함께 씁니다.",
			want: "**AEAD**(인증된 암호화)와 **Nonce**(난수)를 함께 씁니다.",
		},
		{
			name: "adjacent_bold_and_quoted_bold_no_false_positive",
			in:   "**OIDC**: 발렛 키 위에 **\"방문자 신원\"**을 얹습니다.",
			want: "**OIDC**: 발렛 키 위에 \"**방문자 신원**\"을 얹습니다.",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := FixMarkdownLine(tc.in)
			if got != tc.want {
				t.Errorf("\ngot:  %s\nwant: %s", got, tc.want)
			}
			if rem := DetectBrokenBoldSpans(got); len(rem) > 0 {
				t.Errorf("result still contains broken CommonMark bold: %v in %s", rem, got)
			}
		})
	}
}

func TestFixMarkdown_PreservesCodeFences(t *testing.T) {
	tmp := t.TempDir()
	p := filepath.Join(tmp, "sample.md")
	src := "본문 **암호화(AES)**가 중요합니다.\n\n```md\n**코드블록(유지)**가 그대로\n```\n"
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := FixMarkdown(p, false)
	if err != nil {
		t.Fatalf("FixMarkdown failed: %v", err)
	}
	if rep.FixedSpans != 1 || rep.RemainingBrokenSpans != 0 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	got, _ := os.ReadFile(p)
	want := "본문 **암호화**(AES)가 중요합니다.\n\n```md\n**코드블록(유지)**가 그대로\n```\n"
	if string(got) != want {
		t.Errorf("\ngot:\n%s\nwant:\n%s", string(got), want)
	}
}
