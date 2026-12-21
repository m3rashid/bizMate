import Link from '@/components/lib/link';
import ReactMarkdown, { type Components } from 'react-markdown';
import remarkGfm from 'remark-gfm';

// internal links stay in the app; external ones open in a new tab
const components: Components = {
	a: ({ href, children }) =>
		href?.startsWith('/') ? (
			<Link href={href}>{children}</Link>
		) : (
			<a href={href} target='_blank' rel='noreferrer'>
				{children}
			</a>
		),
};

// Agent text is model output steered by untrusted workspace content: react-markdown escapes raw HTML and
// drops unsafe URLs by default, so it is rendered as Markdown without any HTML passthrough.
export function MarkdownMessage(props: { text: string }) {
	return (
		<div className='[&_a]:underline [&_code]:rounded [&_code]:bg-gray-100 [&_code]:px-1 [&_h1]:font-semibold [&_h2]:font-semibold [&_h3]:font-semibold [&_li]:my-0.5 [&_ol]:list-decimal [&_ol]:ps-5 [&_p]:my-1 [&_pre]:my-1 [&_pre]:overflow-x-auto [&_pre]:rounded [&_pre]:bg-gray-100 [&_pre]:p-2 [&_pre_code]:bg-transparent [&_pre_code]:p-0 [&_table]:my-1 [&_table]:border-collapse [&_td]:border [&_td]:px-1.5 [&_th]:border [&_th]:px-1.5 [&_ul]:list-disc [&_ul]:ps-5'>
			<ReactMarkdown remarkPlugins={[remarkGfm]} components={components}>
				{props.text}
			</ReactMarkdown>
		</div>
	);
}
