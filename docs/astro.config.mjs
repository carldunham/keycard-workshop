// @ts-check
import { defineConfig } from 'astro/config';
import starlight from '@astrojs/starlight';

// https://astro.build/config
export default defineConfig({
	site: 'https://keycard-workshop.vercel.app', // TODO: set real deploy URL
	integrations: [
		starlight({
			title: 'Workshop',
			description:
				'Build an LLM-enhanced MCP server protected by Keycard — from scratch.',
			logo: {
				// Keycard wordmark; Starlight swaps by color scheme.
				light: './public/logo/light.svg',
				dark: './public/logo/dark.svg',
				replacesTitle: false,
			},
			favicon: '/favicon.svg',
			customCss: ['./src/styles/theme.css'],
			social: [
				{
					icon: 'github',
					label: 'Workshop repo',
					href: 'https://github.com/keycardai/keycard-workshop', // TODO: confirm repo URL
				},
			],
			sidebar: [
				{ label: 'Start here', slug: 'index' },
				{
					label: 'Chapters',
					items: [
						{ label: '0 · Prerequisites', slug: 'chapters/00-prerequisites' },
						{ label: '1 · Scaffold the MCP server', slug: 'chapters/01-scaffold' },
						{ label: '2 · Configure Keycard', slug: 'chapters/02-configure-keycard' },
						{ label: '3 · Protect the MCP server', slug: 'chapters/03-protect' },
						{ label: '4 · Connect your agent', slug: 'chapters/04-client-auth' },
						{ label: '5 · Read the datastore', slug: 'chapters/05-datastore' },
						{ label: '6 · Integrate the LLM', slug: 'chapters/06-llm' },
						{ label: '7 · Integrate Linear', slug: 'chapters/07-linear' },
						{ label: '8 · Block it with policy', slug: 'chapters/08-policy' },
						{ label: '9 · The finished server', slug: 'chapters/09-walkthrough' },
					],
				},
				{
					label: 'Reference',
					items: [
						{ label: 'Break-glass checkpoints', slug: 'reference/checkpoints' },
						{ label: 'Troubleshooting', slug: 'reference/troubleshooting' },
					],
				},
			],
		}),
	],
});
