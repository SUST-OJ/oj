import { api } from './index';

export class AuthState {
	user = $state<any>(null);
	initialized = $state(false);

	async init() {
		try {
			const { data, error } = await api.GET('/v1/users/me');
			if (!error && data?.success && data.data) {
				this.user = data.data;
			} else {
				this.user = null;
			}
		} catch (e) {
			console.error('Failed to initialize auth', e);
			this.user = null;
		} finally {
			this.initialized = true;
		}
	}

	async signout() {
		try {
			await api.POST('/v1/auth/signout');
		} catch (e) {
			console.error('Signout request failed', e);
		} finally {
			this.user = null;
		}
	}
}

export const authState = new AuthState();
