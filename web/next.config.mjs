/** @type {import('next').NextConfig} */
const nextConfig = {
	eslint: { ignoreDuringBuilds: true },
	// the floating dev-tools badge is noise in product screenshots and previews
	devIndicators: false,
	async headers() {
		return [
			{
				// the OAuth consent screen must never be framed
				source: '/oauth/:path*',
				headers: [
					{ key: 'Content-Security-Policy', value: "frame-ancestors 'none'" },
					{ key: 'X-Frame-Options', value: 'DENY' },
				],
			},
		];
	},
};

if (process.env.NODE_ENV === 'development' && !process.env.NEXT_PUBLIC_BACKEND_API) {
	throw new Error('NEXT_PUBLIC_BACKEND_API is not set — copy web/.env.example to web/.env.local, then restart the dev server');
}

export default nextConfig;
