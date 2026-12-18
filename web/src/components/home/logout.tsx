'use client';

import { apiClient, getApiErrorMessage } from '@/api/config';
import { getQueryClient } from '@/api/provider';
import { clearStoredPrefix } from '@/hooks/usePersistentState';
import { toast } from 'sonner';
import { useTranslation } from 'react-i18next';

export function Logout(props: { handleClick?: () => Promise<void> }) {
	const { t } = useTranslation();

	async function handleLogout() {
		try {
			const res = await apiClient<{ success: boolean; message?: string }>('/auth/logout', { method: 'POST' });
			if (!res?.success) throw new Error(res?.message || t('Failed to logout'));
		} catch (err) {
			toast.error(getApiErrorMessage(err, t('Failed to logout')));
			return;
		}

		// the API already expired the httpOnly cookie; a server-side clear (when one exists) must not block the redirect
		try {
			await props.handleClick?.();
		} catch {
			// navigate anyway: the backend session is gone
		}
		getQueryClient().clear();
		// the agent transcript is not persisted, but purge anything an older build left behind
		clearStoredPrefix(window.localStorage, 'bizmate:agent:messages:');
		// full navigation drops every cached RSC/query payload from the old user
		window.location.assign('/auth/login');
	}

	return (
		<button
			type='button'
			onClick={handleLogout}
			className='focus-visible:outline-primary m-0 block w-full cursor-pointer rounded-lg px-2 py-1 text-start hover:bg-gray-100 hover:font-semibold focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2'
		>
			{t('Logout')}
		</button>
	);
}
