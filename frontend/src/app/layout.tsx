import type { Metadata } from "next";
import { Inter } from "next/font/google";
import "./globals.css";
import { Toaster } from "sonner";
import { ToastGuard } from "@/components/app/toast-guard";

const inter = Inter({
  subsets: ["latin"],
  variable: "--font-inter",
  display: "swap",
});

export const metadata: Metadata = {
  title: "Sistem Payroll & HRIS Indonesia",
  description: "Internal payroll system with employee self-service portal, PPh 21 TER, and BPJS compliance",
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html lang="id" className={inter.variable}>
      <body className={`${inter.className} font-sans antialiased`}>
        {children}
        <ToastGuard />
        <Toaster position="top-right" richColors />
      </body>
    </html>
  );
}
