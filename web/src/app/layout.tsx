import "./globals.css";
import "@xyflow/react/dist/style.css";
import TanstackQueryProvider from "@/api/provider";
import {
  getLocaleDirection,
  isSupportedLanguage,
  languageCookie,
  SupportedLanguage,
} from "@/translations/locale";
import { TranslationProvider } from "@/translations/provider";
import { getTailwindColor } from "@/utils/helpers";
import CheckCircleIcon from "@heroicons/react/20/solid/CheckCircleIcon";
import ExclamationTriangleIcon from "@heroicons/react/20/solid/ExclamationTriangleIcon";
import InformationCircleIcon from "@heroicons/react/20/solid/InformationCircleIcon";
import XCircleIcon from "@heroicons/react/20/solid/XCircleIcon";
import type { Metadata } from "next";
import { ViewTransitions } from "next-view-transitions";
import {
  Inter,
  Noto_Sans_Arabic,
  Noto_Sans_Devanagari,
} from "next/font/google";
import { cookies } from "next/headers";
import NextTopLoader from "nextjs-toploader";
import { PropsWithChildren } from "react";
import { Toaster } from "sonner";

const inter = Inter({ subsets: ["latin"], variable: "--font-inter" });
const devanagari = Noto_Sans_Devanagari({
  subsets: ["devanagari"],
  display: "swap",
  variable: "--font-devanagari",
});
// Naskh rather than Nastaliq: legible at UI sizes without extra line height
const arabic = Noto_Sans_Arabic({
  subsets: ["arabic"],
  display: "swap",
  variable: "--font-arabic",
});

export const metadata: Metadata = {
  title: "Bizmate",
  description: "Bizmate",
};

export default async function RootLayout({
  children,
}: Readonly<PropsWithChildren>) {
  const cookieLanguage = (await cookies()).get(languageCookie)?.value;
  const language: SupportedLanguage = isSupportedLanguage(cookieLanguage)
    ? cookieLanguage
    : "en";

  return (
    <ViewTransitions>
      <html lang={language} dir={getLocaleDirection(language)}>
        <body
          className={`${inter.variable} ${devanagari.variable} ${arabic.variable} font-sans`}
        >
          <TranslationProvider language={language}>
            <TanstackQueryProvider>
              <NextTopLoader color={getTailwindColor("primary")} />
              <Toaster
                duration={5000}
                position="top-center"
                pauseWhenPageIsHidden
                icons={{
                  error: <XCircleIcon />,
                  success: <CheckCircleIcon />,
                  info: <InformationCircleIcon />,
                  warning: <ExclamationTriangleIcon />,
                }}
                toastOptions={{
                  unstyled: true,
                  classNames: {
                    icon: "w-6 h-6",
                    error: "border-red-100 text-red-400",
                    info: "border-blue-100 text-blue-400",
                    success: "border-green-200 text-green-400",
                    warning: "border-yellow-200 text-yellow-400",
                    title: "text-black font-sans font-medium text-sm",
                    toast:
                      "flex w-full gap-2 rounded-md border border-l-4 bg-white p-2 shadow-lg items-center",
                  },
                }}
              />
              {children}
            </TanstackQueryProvider>
          </TranslationProvider>
        </body>
      </html>
    </ViewTransitions>
  );
}
