import { defineEnvVars } from '@sveltejs/kit/env';

export const variables = defineEnvVars({
	PUBLIC_API_URL: {
		public: true,
		description:
			'Base URL of the backend API. Read at runtime; defaults to http://localhost:3437 when unset.',
		schema: (value) => value || undefined
	}
});
