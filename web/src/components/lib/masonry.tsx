'use client';

import { ReactNode, useEffect, useState } from 'react';
import Masonry, { ResponsiveMasonry, ResponsiveMasonryProps } from 'react-responsive-masonry';

export type MasonryGridProps = {
	children: ReactNode;
	columnsCountBreakPoints?: ResponsiveMasonryProps['columnsCountBreakPoints'];
	gutter?: string;
	className?: string;
	masonryClassName?: string;
};

export function MasonryGrid(props: MasonryGridProps) {
	const [mounted, setMounted] = useState(false);
	useEffect(() => setMounted(true), []);

	if (!mounted) {
		return (
			<Masonry columnsCount={1} gutter={props.gutter} className={props.masonryClassName}>
				{props.children}
			</Masonry>
		);
	}

	return (
		<ResponsiveMasonry columnsCountBreakPoints={props.columnsCountBreakPoints} className={props.className}>
			<Masonry gutter={props.gutter} className={props.masonryClassName}>
				{props.children}
			</Masonry>
		</ResponsiveMasonry>
	);
}
