/** @type {import('next').NextConfig} */
const nextConfig = {
	eslint: { ignoreDuringBuilds: true },
};

if (process.env.NODE_ENV === 'development' && !process.env.NEXT_PUBLIC_BACKEND_API) {
	throw new Error('NEXT_PUBLIC_BACKEND_API is not set — copy web/.env.example to web/.env.local, then restart the dev server');
}

export default nextConfig;
