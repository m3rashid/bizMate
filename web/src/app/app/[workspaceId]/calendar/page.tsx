import { getUserFromCookie } from '@/actions/auth';
import { CalendarPossibleQueryParams } from '@/hooks/calendarHelpers';
import { NextjsPageProps } from '@/utils/types';
import { redirect } from 'next/navigation';

export default async function CalendarPage(props: NextjsPageProps<{ workspaceId: string }, CalendarPossibleQueryParams>) {
	const params = await props.params;
	const searchParams = await props.searchParams;
	const user = await getUserFromCookie();

	if (!user) return null;
	// keep the view/date a shared link carried
	const query = new URLSearchParams()
	const known: Array<keyof CalendarPossibleQueryParams> = ['view', 'year', 'month', 'day']
	for (const key of known) {
		const value = searchParams[key]
		if (value !== undefined && value !== '') query.set(key, String(value))
	}
	const suffix = query.size > 0 ? `?${query.toString()}` : ''
	return redirect(`/app/${params.workspaceId}/calendar/${user.userId}${suffix}`);
}
