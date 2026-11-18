import createClient from 'openapi-fetch';
import { PUBLIC_API_URL as API_URL_FROM_ENV } from '$app/env/public';
import type { paths } from './schema';

/**
 * The base URL of the backend API, loaded dynamically from SvelteKit environment
 * variables at runtime, falling back to the default backend port in development.
 */
export const PUBLIC_API_URL = API_URL_FROM_ENV || 'http://localhost:3437';

/**
 * Creates a new instance of the API client.
 * Specifying a custom fetch is crucial for SvelteKit load functions during SSR.
 *
 * @param customFetch Optional SvelteKit-provided fetch function
 * @returns A fully typed openapi-fetch client
 */
export function createApiClient(customFetch?: typeof fetch) {
	const f = customFetch || fetch;
	return createClient<paths>({
		baseUrl: PUBLIC_API_URL,
		fetch: (input: any, init?: any) => {
			return f(input, {
				...init,
				credentials: init?.credentials || 'include'
			});
		}
	});
}

/**
 * The default global API client instance for client-side use.
 */
export const api = createApiClient();

/**
 * Normalizes internal S3 container endpoints to localhost URLs
 * so they can be fetched/loaded correctly by the user's browser.
 */
export function formatS3Url(url?: string): string {
	if (!url) return '';
	if (url.startsWith('http://s3:9000')) {
		return url.replace('http://s3:9000', 'http://localhost:9000');
	}
	return url;
}
