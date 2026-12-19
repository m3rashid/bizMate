import english from './english.json';
import hindi from './hindi.json';
import { createTranslationInstance, resources, supportedLanguages } from './index';
import { getCookieLanguage, getLocaleDirection, isSupportedLanguage } from './locale';
import { features } from '@/views/(home)/components/featureList';
import { changelogs } from '@/views/changelogs/components/data';
import { apps, sideApp } from '@/components/home/appsList';
import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import * as ts from 'typescript';
import { describe, expect, it } from 'vitest';

describe('translations', () => {
	it('provides every supported locale for every English resource key', () => {
		for (const language of supportedLanguages) {
			expect(Object.keys(resources[language].translation).sort(), language).toEqual(Object.keys(resources.en.translation).sort());
		}
	});

	it('translates every English key except literals', () => {
		const literals = new Set(['BizMate Hero', 'rashid@bizmate.com', 'true', 'false', 'ID']);
		for (const language of ['hi', 'ur'] as const) {
			const untranslated = Object.keys(english).filter(
				(key) =>
					!literals.has(key) &&
					(resources[language].translation as Record<string, string>)[key] === (english as Record<string, string>)[key],
			);
			expect(untranslated, language).toEqual([]);
		}
	});

	it('pluralizes the action count', () => {
		const englishI18n = createTranslationInstance('en');
		expect(englishI18n.t('{{count}} actions', { count: 1 })).toBe('1 action');
		expect(englishI18n.t('{{count}} actions', { count: 0 })).toBe('0 actions');
		expect(englishI18n.t('{{count}} actions', { count: 2 })).toBe('2 actions');

		const hindiI18n = createTranslationInstance('hi');
		expect(hindiI18n.t('{{count}} actions', { count: 1 })).toBe('1 क्रिया');
		expect(hindiI18n.t('{{count}} actions', { count: 2 })).toBe('2 क्रियाएँ');

		const urduI18n = createTranslationInstance('ur');
		expect(urduI18n.t('{{count}} actions', { count: 1 })).toBe('1 کارروائی');
		expect(urduI18n.t('{{count}} actions', { count: 2 })).toBe('2 کارروائیاں');
	});

	it('initializes the selected locale without silently falling back for missing keys', () => {
		const i18n = createTranslationInstance('hi');
		expect(i18n.language).toBe('hi');
		expect(i18n.t('Manage your organization with confidence')).not.toBe('Manage your organization with confidence');
		expect(i18n.t('missing translation')).toBe('missing translation');
	});

	it('changes translated copy when the runtime locale changes', async () => {
		const i18n = createTranslationInstance('en');
		expect(i18n.t('Manage your organization with confidence')).toBe(english['Manage your organization with confidence']);
		await i18n.changeLanguage('hi');
		expect(i18n.t('Manage your organization with confidence')).toBe(hindi['Manage your organization with confidence']);
		await i18n.changeLanguage('ur');
		expect(i18n.t('Manage your organization with confidence')).toBe(resources.ur.translation['Manage your organization with confidence']);
	});
});

describe('translations', () => {
	it('provides Hindi entries for every English key and translates core journey copy', () => {
		expect(Object.keys(hindi).sort()).toEqual(Object.keys(english).sort());
		expect(hindi['Manage your organization with confidence']).not.toBe(english['Manage your organization with confidence']);
		expect(hindi['Login to Continue']).not.toBe(english['Login to Continue']);
		expect(hindi['Form title']).not.toBe(english['Form title']);
		expect(hindi['Choose Workspace']).not.toBe(english['Choose Workspace']);
		expect(hindi['No pending invitations']).not.toBe(english['No pending invitations']);
		expect(hindi['Show password']).toBe('पासवर्ड दिखाएं');
		expect(hindi['Hide password']).toBe('पासवर्ड छिपाएं');
		expect(hindi['Brand Logo']).toBe('ब्रांड लोगो');
		expect(hindi['Please enter your full name here']).not.toBe(english['Please enter your full name here']);
		expect(hindi['Bare Permissions']).not.toBe(english['Bare Permissions']);
		expect(hindi['Member Details']).not.toBe(english['Member Details']);
		expect(hindi['Confirm']).not.toBe(english['Confirm']);
		expect(hindi['Id']).toBe('आईडी');
		expect(hindi['Provider']).toBe('प्रदाता');
		expect(hindi['Created at']).toBe('बनाने का समय');
		expect(hindi['Deactivated']).not.toBe(english['Deactivated']);
		expect(hindi['Avatar']).not.toBe(english['Avatar']);
		expect(hindi['Role ID']).not.toBe(english['Role ID']);
		expect(hindi['Role name']).not.toBe(english['Role name']);
	});
});

describe('frontend translation references', () => {
	it('includes every static app, feature, and changelog message in both locales', () => {
		const messages = [
			...[...apps, sideApp].flatMap((app) => [app.name, app.description, ...app.routes.flatMap((route) => [route.name, route.description])]),
			...features.flatMap((feature) => [
				feature.title,
				feature.description,
				...feature.details.flatMap((detail) => [detail.title, detail.description]),
			]),
			...changelogs.flatMap((change) => [change.tldr, ...change.changes]),
		];
		expect(messages.filter((message) => !(message in english))).toEqual([]);
		expect(messages.filter((message) => !(message in hindi))).toEqual([]);
		expect(messages.filter((message) => !(message in resources.ur.translation))).toEqual([]);
	});

	it('includes every statically referenced translation key in both locales', () => {
		const keys = new Set<string>();
		const sourceFiles: string[] = [];
		const visitDirectory = (directory: string) => {
			for (const entry of readdirSync(directory, { withFileTypes: true })) {
				const path = join(directory, entry.name);
				if (entry.isDirectory()) visitDirectory(path);
				else if (/\.(tsx|ts)$/.test(entry.name) && !entry.name.endsWith('.test.ts')) sourceFiles.push(path);
			}
		};
		visitDirectory(join(process.cwd(), 'src'));

		for (const path of sourceFiles) {
			const source = readFileSync(path, 'utf8');
			const file = ts.createSourceFile(path, source, ts.ScriptTarget.Latest, true, path.endsWith('.tsx') ? ts.ScriptKind.TSX : ts.ScriptKind.TS);
			const collect = (node: ts.Node) => {
				if (
					ts.isCallExpression(node) &&
					(ts.isIdentifier(node.expression)
						? node.expression.text === 't'
						: ts.isPropertyAccessExpression(node.expression) && node.expression.name.text === 't') &&
					ts.isStringLiteral(node.arguments[0])
				) {
					keys.add(node.arguments[0].text);
				}
				if (ts.isJsxAttribute(node) && node.name.getText(file) === 'text' && node.initializer && ts.isStringLiteral(node.initializer)) {
					keys.add(node.initializer.text);
				}
				ts.forEachChild(node, collect);
			};
			collect(file);
		}

		expect([...keys].filter((key) => !(key in english))).toEqual([]);
		expect([...keys].filter((key) => !(key in hindi))).toEqual([]);
		expect([...keys].filter((key) => !(key in resources.ur.translation))).toEqual([]);
	});
});

describe('locale direction', () => {
	it('marks Urdu RTL and keeps Arabic as an unsupported RTL fixture', () => {
		expect(getLocaleDirection('en')).toBe('ltr');
		expect(getLocaleDirection('hi')).toBe('ltr');
		expect(getLocaleDirection('ur')).toBe('rtl');
		expect(getLocaleDirection('ar')).toBe('rtl');
		expect(getLocaleDirection('toString')).toBe('ltr');
		expect(isSupportedLanguage('ar')).toBe(false);
		expect(resources).not.toHaveProperty('ar');
	});
});

describe('getCookieLanguage', () => {
	it('reads supported locales from cookies', () => {
		expect(getCookieLanguage('session=abc; bizmate-locale=hi')).toBe('hi');
		expect(getCookieLanguage('bizmate-locale=ur')).toBe('ur');
		expect(getCookieLanguage('bizmate-locale=en')).toBe('en');
	});

	it('ignores missing and unsupported locales', () => {
		expect(getCookieLanguage('session=abc')).toBeUndefined();
		expect(getCookieLanguage('bizmate-locale=fr')).toBeUndefined();
	});
});
