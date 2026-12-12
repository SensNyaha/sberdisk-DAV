package auth

import (
	"context"
	"net/url"
	"time"

	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
)

// This mirrors the earlier, working Playwright approach: click a recognised
// "Continue"/"Yes" control ONLY when the Sber ID page explicitly presents
// confirmation of an already recognised account. Never submit a password,
// OTP, phone number, QR or generic consent form.
func isAllowedSSOPage(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	switch u.Hostname() {
	case "id.sber.ru", "online.sberbank.ru":
		return true
	default:
		return false
	}
}

func findOneKnownAccountPage(targets []*target.Info) target.ID {
	var result target.ID
	for _, info := range targets {
		if info == nil || info.Type != "page" || !isAllowedSSOPage(info.URL) {
			continue
		}
		// Multiple Sber ID tabs: ambiguous, do not approve either.
		if result != "" {
			return ""
		}
		result = info.TargetID
	}
	return result
}

const confirmationSelectorFunction = `(document, location) => {
	if (location.protocol !== "https:" ||
		!["id.sber.ru", "online.sberbank.ru"].includes(location.hostname))
		return "";

	const text = document.body?.innerText || "";
	const visible = el => {
		const rect = el.getBoundingClientRect();
		const style = window.getComputedStyle(el);
		return rect.width > 0 && rect.height > 0 &&
			style.display !== "none" && style.visibility !== "hidden";
	};
	// A known-account heading can also appear on a phone/OTP/password
	// screen. Never activate Continue while interactive entry is present.
	if ([...document.querySelectorAll("input, textarea, [contenteditable='true']")]
		.some(el => visible(el) && !el.disabled &&
			!["hidden", "button", "submit", "checkbox", "radio"].includes(el.type)))
		return "";
	if (/введите[\s\S]{0,60}(?:код|парол)|одноразов|капч|captcha|QR[\s-]*код|сканиру/i.test(text))
		return "";
	const confirmedKnownAccountScreen =
		/это\s+вы\s*[,?!]/i.test(text) ||
		/если\s+мы\s+угадали[\s\S]{0,150}вход\s+по\s+сбер\s*id/i.test(text) ||
		/подтверди(?:те|ть)[\s\S]{0,100}(?:аккаунт|уч[её]тн)/i.test(text);

	if (!confirmedKnownAccountScreen)
		return "";

	const actionable = [...document.querySelectorAll("button, input[type='submit']")]
		.filter(el => {
			const label = (el.tagName === "INPUT" ? el.value : el.innerText)
				.replace(/\s+/g, " ").trim();
			if (!(/^(?:Продолжить|Да(?:\s*[,!]?(?:\s*войти|\s*это\s+я))?)$/i.test(label)))
				return false;
			const rect = el.getBoundingClientRect();
			const style = window.getComputedStyle(el);
			return rect.width > 0 && rect.height > 0 &&
				style.display !== "none" &&
				style.visibility !== "hidden" &&
				!el.disabled && el.getAttribute("aria-disabled") !== "true";
		});

	// Never select one of several similar buttons.
	if (actionable.length !== 1) return "";

	const marker = "data-sberdisk-ssorenew-confirm";
	for (const old of document.querySelectorAll("[" + marker + "]"))
		old.removeAttribute(marker);
	actionable[0].setAttribute(marker, "candidate");
	return "[" + marker + "='candidate']";
}`

const confirmationSelectorScript = `(` + confirmationSelectorFunction + `)(document, location)`

// interactiveAuthRequiredFunction recognizes only signs that a user must
// continue SSO manually. It inspects control types and generic challenge labels;
// it never reads or returns field values, cookies, or page text.
const interactiveAuthRequiredFunction = `(document, location) => {
	if (location.protocol !== "https:" ||
		!["id.sber.ru", "online.sberbank.ru"].includes(location.hostname))
		return false;
	const visible = el => {
		const rect = el.getBoundingClientRect();
		const style = window.getComputedStyle(el);
		return rect.width > 0 && rect.height > 0 &&
			style.display !== "none" && style.visibility !== "hidden";
	};
	const interactive = [...document.querySelectorAll("input, textarea, select, [contenteditable='true']")]
		.some(el => {
			const type = (el.getAttribute("type") || "").toLowerCase();
			return visible(el) && !el.disabled &&
				!["hidden", "button", "submit", "checkbox", "radio", "reset", "image"].includes(type);
		});
	if (interactive) return true;
	const text = document.body?.innerText || "";
	return /(?:mfa|otp|captcha|капч|одноразов|введите[\s\S]{0,80}(?:код|парол)|подтвердите[\s\S]{0,80}(?:личност|номер|телефон)|qr[\s-]*код|сканиру)/i.test(text);
}`

const interactiveAuthRequiredScript = `(` + interactiveAuthRequiredFunction + `)(document, location)`

// ssoInteractionRequired checks only exact HTTPS Sber ID pages. Any visible
// login input or recognized challenge means the unattended flow must stop and
// let the user act; no input is submitted or inspected for its value.
func ssoInteractionRequired(browserCtx context.Context) bool {
	infos, err := chromedp.Targets(browserCtx)
	if err != nil {
		return false
	}
	var pages []*target.Info
	for _, info := range infos {
		if info != nil && info.Type == "page" && isAllowedSSOPage(info.URL) {
			pages = append(pages, info)
		}
	}
	if len(pages) > 1 {
		return true
	}
	for _, info := range pages {
		tab, detach := chromedp.NewContext(browserCtx,
			chromedp.WithTargetID(info.TargetID), chromedp.WithDetachOnCancel())
		ctx, cancel := context.WithTimeout(tab, 2*time.Second)
		required, evalErr := chromedp.Run(ctx,
			chromedp.Evaluate[bool](interactiveAuthRequiredScript))
		cancel()
		detach()
		if evalErr == nil && required {
			return true
		}
	}
	return false
}

// clickRecognizedAccountConfirmation attaches to a single, known Sber ID tab
// and detaches without closing it. A missing or unrecognised screen is NOT an
// authorization to click generic Continue/Yes buttons.
func clickRecognizedAccountConfirmation(browserCtx context.Context) bool {
	infos, err := chromedp.Targets(browserCtx)
	if err != nil {
		return false
	}
	id := findOneKnownAccountPage(infos)
	if id == "" {
		return false
	}
	tab, detach := chromedp.NewContext(browserCtx,
		chromedp.WithTargetID(id), chromedp.WithDetachOnCancel())
	defer detach()
	ctx, cancel := context.WithTimeout(tab, 5*time.Second)
	defer cancel()

	selector, err := chromedp.Run(ctx, chromedp.Evaluate[string](confirmationSelectorScript))
	if err != nil || selector == "" {
		return false
	}
	_, err = chromedp.Run(ctx, chromedp.Click(chromedp.CSS(selector)))
	return err == nil
}
