// @ts-check
import { defineConfig } from 'astro/config';
import starlight from '@astrojs/starlight';
import rehypeExternalLinks from 'rehype-external-links';
import remarkGfm from 'remark-gfm';

// https://astro.build/config
export default defineConfig({
	site: 'https://keycard-workshop.vercel.app', // TODO: set real deploy URL
	markdown: {
		// GFM tables/strikethrough don't render in .mdx by default here; force the plugin on.
		remarkPlugins: [remarkGfm],
		// External links open in a new tab; internal nav stays in-tab.
		rehypePlugins: [
			[rehypeExternalLinks, { target: '_blank', rel: ['noopener', 'noreferrer'] }],
		],
	},
	integrations: [
		starlight({
			title: 'Workshop',
			pagefind: false,
			description:
				'Build an LLM-enhanced MCP server protected by Keycard.',
			// Custom holographic tile + wordmark, matching the Keycard console header.
			components: {
				SiteTitle: './src/components/SiteTitle.astro',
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
				{ label: 'Prerequisites', slug: 'prerequisites' },
				{
					label: 'Chapters',
					items: [
						{ label: '0 - Clone the workshop', slug: 'chapters/00-clone' },
						{ label: '1 - Set up Keycard', slug: 'chapters/01-keycard-setup' },
						{ label: '2 - Protect the MCP server', slug: 'chapters/02-protect' },
						{ label: '3 - Authenticate your agent', slug: 'chapters/03-agent-login' },
						{ label: '4 - Read from a real datastore', slug: 'chapters/04-datastore' },
						{ label: '5 - Mask PII with an LLM', slug: 'chapters/05-llm-masking' },
						{ label: '6 - Delegate access to Linear', slug: 'chapters/06-linear-oauth' },
						{ label: '7 - Block overreach with policy', slug: 'chapters/07-policy' },
						{ label: '8 - The finished server', slug: 'chapters/08-walkthrough' },
					],
				},
				{
					label: 'Reference',
					items: [
						{ label: 'Checkpoints', slug: 'reference/checkpoints' },
						{ label: 'Troubleshooting', slug: 'reference/troubleshooting' },
					],
				},
			],
		}),
	],
});
