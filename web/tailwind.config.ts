import { Config } from 'tailwindcss';
import defaultTheme from 'tailwindcss/defaultTheme';

const config: Config = {
	content: ['./index.html', './src/**/*.{html,js,jsx,tx,tsx}', './node_modules/react-tailwindcss-datepicker/dist/index.esm.js'],
	theme: {
		extend: {
			fontFamily: {
				sans: ['var(--font-inter)', 'var(--font-devanagari)', 'var(--font-arabic)', ...defaultTheme.fontFamily.sans],
			},
			colors: {
				primary: '#7c3aed', // violet-600
				primaryDark: '#6d28d9', // violet-700
				primaryLight: '#ddd6fe', // violet-200

				danger: '#e11d48', // rose-600: 4.7:1 on white, AA for normal text
				dangerLight: '#fecdd3', // rose-200

				secondary: '#22d3ee', // cyan-400
				secondaryLight: '#a5f3fc', // cyan-200

				disabled: '#6b7280', // gray-500: 4.83:1 on white, AA for normal text
				disabledLight: '#e5e7eb', // gray-200

				success: '#15803d', // green-700: 5:1 on white, AA for normal text
				successLight: '#bbf7d0', // green-200

				pageBg: '#e5e7eb', // gray-200
				borderColor: '#d1d5db', // gray-300

				// set per workspace from its chosen color; brand violet elsewhere
				workspace: 'var(--workspace-color, #7c3aed)',

				textColor: '#111827', // gray-900

				linkVisited: '#9333ea', // purple-600
				linkUnvisited: '#2563eb', // blue-600
				linkActive: '#db2777', // pink-600

				skeletonLight: '#e5e7eb', // gray-200
				skeletonDark: '#d1d5db', // gray-300
			},
		},
	},
	plugins: [],
};

export default config;
