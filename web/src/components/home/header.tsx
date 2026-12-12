import { getUserFromCookie, logout } from '@/actions/auth';
import { AppDrawer } from '@/components/home/appDrawer';
import { LanguageSwitcher } from '@/components/home/languageSwitcher';
import { NotificationBell } from '@/components/home/notificationBell';
import { Logout } from '@/components/home/logout';
import { WorkspaceBadge } from '@/components/home/workspaceAccent';
import { BrandLogo } from '@/components/lib/brandLogo';
import { PopoverMenu } from '@/components/lib/popoverMenu';
import { TranslatedText } from '@/translations/translatedText';
import { Link } from 'next-view-transitions';

export async function Header(props: { workspaceId?: string; hideGotoApp?: boolean }) {
	const user = await getUserFromCookie();

	return (
		<div className='flex h-12 items-center justify-between border-b-2 px-2 print:hidden'>
			<div className='flex gap-1'>
				{!!props.workspaceId ? <AppDrawer workspaceId={props.workspaceId} /> : null}
				<Link
					href={props.workspaceId ? `/app/${props.workspaceId}` : '/'}
					className='flex cursor-pointer select-none items-center gap-1 hover:text-primary'
				>
					<BrandLogo imgClassName='h-7 w-7' viewTransitionName='brandLogoImage' />
					<h2 className='m-0 hidden p-0 text-xl font-bold sm:block'>Bizmate</h2>
				</Link>
				{!!props.workspaceId ? (
					<>
						<span aria-hidden className='self-center text-disabled'>
							/
						</span>
						<WorkspaceBadge workspaceId={props.workspaceId} />
					</>
				) : null}
			</div>

			<div className='flex items-center gap-2'>
				{!!props.workspaceId && !!user ? <NotificationBell workspaceId={props.workspaceId} /> : null}
				<LanguageSwitcher />
				{!!props.workspaceId && !!user ? (
					<>
						<PopoverMenu position='left' trigger={<TranslatedText text='Actions' />} popoverPanelClassName='min-w-56 p-2'>
							<div className='cursor-not-allowed p-2 text-disabled'>{user.email}</div>
							<Link href='/app/account' className='m-0 block cursor-pointer rounded-lg px-2 py-1 hover:bg-gray-100 hover:font-semibold'>
								<TranslatedText text='Account Settings' />
							</Link>
							<Logout handleClick={logout} />
							<Link href='/app' className='m-0 block cursor-pointer rounded-lg px-2 py-1 hover:bg-gray-100 hover:font-semibold'>
								<TranslatedText text='Change Workspace' />
							</Link>
						</PopoverMenu>
					</>
				) : (
					<div className='flex gap-2'>
						{!user || !user.userId ? (
							<Link href='/auth/login'>
								<TranslatedText text='Login' />
							</Link>
						) : props.hideGotoApp ? null : (
							<Link href='/app'>
								<TranslatedText text='Goto App' />
							</Link>
						)}
					</div>
				)}
			</div>
		</div>
	);
}
