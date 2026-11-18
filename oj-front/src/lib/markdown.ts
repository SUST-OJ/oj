import DOMPurify from 'dompurify';

/** Escapes text so it can be safely interpolated into HTML. */
export function escapeHtml(text: string): string {
	return text
		.replace(/&/g, '&amp;')
		.replace(/</g, '&lt;')
		.replace(/>/g, '&gt;')
		.replace(/"/g, '&quot;')
		.replace(/'/g, '&#39;');
}

/**
 * Renders user-authored Markdown (problem statements, notes, editorials) to HTML that is
 * safe to pass to `{@html}`.
 *
 * `marked` is loaded from a CDN in `app.html`, so it is only available in the browser.
 * Its output is always sanitized with DOMPurify. When `marked` is not available (SSR, or
 * before the script has loaded) the text is HTML-escaped and only line breaks are kept.
 */
export function renderMarkdown(text: string | null | undefined): string {
	const source = text ?? '';
	const marked = typeof window !== 'undefined' ? (window as any).marked : undefined;
	if (marked) {
		try {
			return DOMPurify.sanitize(marked.parse(source));
		} catch (e) {
			console.error(e);
		}
	}
	return escapeHtml(source).replace(/\n/g, '<br/>');
}
