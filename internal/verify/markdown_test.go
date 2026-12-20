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
		{
			name: "multi_backtick_inline_code_ignored",
			in:   "예시 ``**코드(유지)**가`` 그리고 **실제(수정)**가 적용됩니다.",
			want: "예시 ``**코드(유지)**가`` 그리고 **실제**(수정)가 적용됩니다.",
		},
		{
			name: "glob_pattern_not_paired",
			in:   "경로 src/**/*.go 및 pkg/**/*.ts 에서 **암호화(AES)**가 실행됩니다.",
			want: "경로 src/**/*.go 및 pkg/**/*.ts 에서 **암호화**(AES)가 실행됩니다.",
		},
		{
			name: "unicode_curly_double_quotes",
			in:   "이 값은 **“토큰 만료”**를 의미합니다.",
			want: "이 값은 “**토큰 만료**”를 의미합니다.",
		},
		{
			name: "unicode_curly_single_quotes",
			in:   "이 값은 **‘토큰 만료’**를 의미합니다.",
			want: "이 값은 ‘**토큰 만료**’를 의미합니다.",
		},
		{
			name: "cjk_corner_brackets",
			in:   "규칙 **「단일 진실 원천」**과 **『핵심 불변식』**을 지킵니다.",
			want: "규칙 「**단일 진실 원천**」과 『**핵심 불변식**』을 지킵니다.",
		},
		{
			name: "cjk_angle_and_lenticular_brackets",
			in:   "문서 **《설계서》**와 **〈부록〉**과 **【주의】**가 포함됩니다.",
			want: "문서 《**설계서**》와 〈**부록**〉과 【**주의**】가 포함됩니다.",
		},
		{
			name: "square_and_fullwidth_brackets",
			in:   "항목 **[필수]**와 **（선택）**이 구분됩니다.",
			want: "항목 [**필수**]와 （**선택**）이 구분됩니다.",
		},
		{
			name: "unpaired_multiple_corner_brackets_not_misunwrapped",
			in:   "**「A」와 「B」**는 다릅니다.",
			want: "**「A」와 「B」** 는 다릅니다.",
		},
		{
			name: "iterative_trailing_parens",
			in:   "**Foo (Bar) (Baz)**는 동작합니다.",
			want: "**Foo**(Bar) (Baz)는 동작합니다.",
		},
		{
			name: "iterative_fullwidth_trailing_parens",
			in:   "**핵심（1차）（2차）**가 실행됩니다.",
			want: "**핵심**（1차）（2차）가 실행됩니다.",
		},
		{
			name: "broken_opening_bold_paren",
			in:   "한글**(영문)**",
			want: "한글 **(영문)**",
		},
		{
			name: "broken_opening_and_closing_quoted_bold",
			in:   `이**"값"**은 중요합니다.`,
			want: `이"**값**"은 중요합니다.`,
		},
		{
			name: "broken_opening_and_closing_paren_bold",
			in:   "한글**(영문)**는",
			want: "한글 **(영문)** 는",
		},
		{
			name: "broken_single_italic_paren",
			in:   "이때 *저장 시 암호화(AES)*가 동작합니다.",
			want: "이때 *저장 시 암호화*(AES)가 동작합니다.",
		},
		{
			name: "broken_single_italic_quotes",
			in:   `여기서 *"키 회전"*은 필수입니다.`,
			want: `여기서 "*키 회전*"은 필수입니다.`,
		},
		{
			name: "broken_underscore_bold_paren",
			in:   "이때 __저장 시 암호화(AES)__가 동작합니다.",
			want: "이때 __저장 시 암호화__(AES)가 동작합니다.",
		},
		{
			name: "broken_underscore_bold_word_before_particle",
			in:   "이 __데이터__를 저장합니다.",
			want: "이 **데이터**를 저장합니다.",
		},
		{
			name: "list_bullet_multiplication_snake_case_untouched",
			in:   "* item with a * b + c * d and foo_bar_baz and foo__bar__baz and x*(a + b) + y*(c + d)",
			want: "* item with a * b + c * d and foo_bar_baz and foo__bar__baz and x*(a + b) + y*(c + d)",
		},
		{
			name: "markdown_link_inside_bold_not_broken",
			in:   "자세한 내용은 **[공식 문서](https://example.com)**를 참고하세요.",
			want: "자세한 내용은 **[공식 문서](https://example.com)** 를 참고하세요.",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := FixMarkdownLine(tc.in)
			if got != tc.want {
				t.Errorf("\ngot:  %s\nwant: %s", got, tc.want)
			}
			if rem := DetectBrokenBoldSpans(got); len(rem) > 0 {
				t.Errorf("result still contains broken CommonMark emphasis: %v in %s", rem, got)
			}
		})
	}
}

func TestFixMarkdown_PreservesCodeFences(t *testing.T) {
	tmp := t.TempDir()
	p := filepath.Join(tmp, "sample.md")
	src := "본문 **암호화(AES)**가 중요합니다.\n\n```md\n**코드블록(유지)**가 그대로\n```\n\n~~~md\n**틸드블록(유지)**가 그대로\n~~~\n\n> ```md\n> **인용코드블록(유지)**가 그대로\n> ```\n\n````md\n```\n**4백틱(유지)**가 그대로\n````\n"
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
	want := "본문 **암호화**(AES)가 중요합니다.\n\n```md\n**코드블록(유지)**가 그대로\n```\n\n~~~md\n**틸드블록(유지)**가 그대로\n~~~\n\n> ```md\n> **인용코드블록(유지)**가 그대로\n> ```\n\n````md\n```\n**4백틱(유지)**가 그대로\n````\n"
	if string(got) != want {
		t.Errorf("\ngot:\n%s\nwant:\n%s", string(got), want)
	}
}
