'use client';

import { apiClient, getApiErrorMessage } from '@/api/config';
import { getQueryClient } from '@/api/provider';
import { toast } from 'sonner';

export function Logout(props: { handleClick: any }) {
	async function handleLogout() {
		try {
			const res = await apiClient('/auth/logout');
			if (!res) throw new Error('Failed to logout');
			await props.handleClick();
			getQueryClient().clear();
			toast.success(res.message || 'You have been logged out');
		} catch (err: any) {
			console.log(err);
			toast.error(getApiErrorMessage(err, 'Failed to logout'));
		}
	}

	return (
		<button
			type='button'
			onClick={handleLogout}
			className='m-0 block w-full cursor-pointer rounded-lg px-2 py-1 text-left hover:bg-gray-100 hover:font-semibold focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary'
		>
			Logout
		</button>
	);
}
