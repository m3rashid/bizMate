import { getUserFromCookie, logout } from '@/actions/auth';
import { AgentSurfaces } from '@/components/apps/agents/agentSurfaces';
import { AppDrawer } from '@/components/home/appDrawer';
import { LanguageSwitcher } from '@/components/home/languageSwitcher';
import { NotificationBell } from '@/components/home/notificationBell';
import { Logout } from '@/components/home/logout';
import { WorkspaceBadge } from '@/components/home/workspaceAccent';
import { BrandLogo } from '@/components/lib/brandLogo';
import { Avatar } from '@/components/lib/image';
import { PopoverMenu } from '@/components/lib/popoverMenu';
import { TranslatedText } from '@/translations/translatedText';
import { Link } from 'next-view-transitions';

function UserAvatar(props: { email: string; avatar?: string }) {
	if (props.avatar) return <Avatar src={props.avatar} alt='' size='small' />;
	return (
		<span aria-hidden className='bg-skeletonLight flex h-6 w-6 items-center justify-center rounded-full text-xs font-semibold uppercase'>
			{props.email.charAt(0)}
		</span>
	);
}

export async function Header(props: { workspaceId?: string; currentPage?: 'account' | 'workspacePicker' }) {
	const user = await getUserFromCookie();

	return (
		<div className='flex h-12 items-center justify-between border-b-2 px-2 print:hidden'>
			<div className='flex gap-1'>
				{!!props.workspaceId ? <AppDrawer workspaceId={props.workspaceId} /> : null}
				<Link
					href={props.workspaceId ? `/app/${props.workspaceId}` : '/'}
					className='hover:text-primary flex cursor-pointer items-center gap-1 select-none'
				>
					<BrandLogo imgClassName='h-7 w-7' viewTransitionName='brandLogoImage' />
					<h2 className='m-0 hidden p-0 text-xl font-bold sm:block'>Bizmate</h2>
				</Link>
				{!!props.workspaceId ? (
					<>
						<span aria-hidden className='text-disabled self-center'>
							/
						</span>
						<WorkspaceBadge workspaceId={props.workspaceId} />
					</>
				) : null}
			</div>

			<div className='flex items-center gap-2'>
				{!!props.workspaceId && !!user ? <AgentSurfaces workspaceId={props.workspaceId} userId={user.userId} /> : null}
				{!!props.workspaceId && !!user ? <NotificationBell workspaceId={props.workspaceId} /> : null}
				<LanguageSwitcher />
				{!!user && (!!props.workspaceId || !!props.currentPage) ? (
					<>
						<PopoverMenu
							position='left'
							trigger={
								<>
									<UserAvatar email={user.email} avatar={user.avatar} />
									<span className='sr-only'>{user.email}</span>
								</>
							}
							popoverPanelClassName='min-w-56 p-2'
						>
							<div className='text-disabled cursor-not-allowed p-2'>{user.email}</div>
							{props.currentPage === 'account' ? (
								<div aria-disabled='true' className='text-disabled cursor-not-allowed rounded-lg px-2 py-1'>
									<TranslatedText text='Account Settings' />
								</div>
							) : (
								<Link href='/app/account' className='m-0 block cursor-pointer rounded-lg px-2 py-1 hover:bg-gray-100 hover:font-semibold'>
									<TranslatedText text='Account Settings' />
								</Link>
							)}
							<Logout handleClick={logout} />
							{props.currentPage === 'workspacePicker' ? (
								<div aria-disabled='true' className='text-disabled cursor-not-allowed rounded-lg px-2 py-1'>
									<TranslatedText text='Change Workspace' />
								</div>
							) : (
								<Link href='/app' className='m-0 block cursor-pointer rounded-lg px-2 py-1 hover:bg-gray-100 hover:font-semibold'>
									<TranslatedText text='Change Workspace' />
								</Link>
							)}
						</PopoverMenu>
					</>
				) : (
					<div className='flex gap-2'>
						{!user || !user.userId ? (
							<Link href='/auth/login'>
								<TranslatedText text='Login' />
							</Link>
						) : (
							<Link href='/app'>
								<TranslatedText text='Go to App' />
							</Link>
						)}
					</div>
				)}
			</div>
		</div>
	);
}
