// Turning API errors into form messages.

import { ApiError } from './api.ts';

/** A form's errors: one per field the server named, and one for the rest. */
export type FormErrors = Record<string, string> & { form?: string };

export function formErrors(e: unknown): FormErrors {
	if (e instanceof ApiError) {
		return e.field ? { [e.field]: e.message } : { form: e.message };
	}
	return { form: 'Something went wrong. Try again.' };
}
