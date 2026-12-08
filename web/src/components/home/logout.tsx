'use client';

import { apiClient, getApiErrorMessage } from '@/api/config';
import { getQueryClient } from '@/api/provider';
import { toast } from 'sonner';
import { useTranslation } from 'react-i18next';

export function Logout(props: { handleClick: any }) {
	const { t } = useTranslation();
	async function handleLogout() {
		try {
			const res = await apiClient('/auth/logout', { method: 'POST' });
			if (!res) throw new Error(t('Failed to logout'));
			await props.handleClick();
			getQueryClient().clear();
			toast.success(res.message || t('You have been logged out'));
		} catch (err: any) {
			console.log(err);
			toast.error(getApiErrorMessage(err, t('Failed to logout')));
		}
	}

	return (
		<button
			type='button'
			onClick={handleLogout}
			className='m-0 block w-full cursor-pointer rounded-lg px-2 py-1 text-left hover:bg-gray-100 hover:font-semibold focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary'
		>
			{t('Logout')}
		</button>
	);
}
