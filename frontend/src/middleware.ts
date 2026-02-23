import createMiddleware from 'next-intl/middleware';
import { NextRequest } from 'next/server';

const intlMiddleware = createMiddleware({
    // A list of all locales that are supported
    locales: ['en', 'zh'],
    // Used when no locale matches
    defaultLocale: 'en',
    localePrefix: 'as-needed',
    localeDetection: true
});

export default function middleware(request: NextRequest) {
    // Attempt IP-based geolocation fallback for the default locale
    const country = request.headers.get('x-vercel-ip-country') || request.headers.get('cf-ipcountry') || '';

    // Only alter behavior if the user hasn't explicitly set a locale cookie
    // next-intl automatically handles the `NEXT_LOCALE` cookie.
    const hasLocaleCookie = request.cookies.has('NEXT_LOCALE');

    // If no cookie is set, and the IP is from a Chinese-speaking region, hint the middleware
    if (!hasLocaleCookie && ['CN', 'TW', 'HK', 'MO'].includes(country.toUpperCase())) {
        // We gently override the Accept-Language header to prioritize Chinese
        // so that next-intl's internal negotiation selects 'zh' as the fallback.
        request.headers.set('accept-language', 'zh-CN,zh;q=0.9,en;q=0.8');
    }

    return intlMiddleware(request);
}

export const config = {
    // Match only internationalized pathnames
    matcher: ['/', '/(zh|en)/:path*', '/((?!api|_next|_vercel|.*\\..*).*)']
};
