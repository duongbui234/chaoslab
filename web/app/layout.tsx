import type { Metadata } from "next";
import { Be_Vietnam_Pro, Saira_Condensed } from "next/font/google";
import "@xyflow/react/dist/style.css";
import "./globals.css";
import Nav from "./nav";
import RecordedNotice from "./recorded-notice";
import { recorded } from "./run";

const text = Be_Vietnam_Pro({ subsets: ["vietnamese", "latin"], weight: ["400", "600"], variable: "--font-text" });
const figures = Saira_Condensed({ subsets: ["vietnamese", "latin"], weight: ["600"], variable: "--font-figures" });

export const metadata: Metadata = {
  title: "Khách bị trừ tiền mấy lần?",
  description: "Gây lỗi có chủ đích trên một hệ thống đặt hàng thật, rồi mở sổ ra kiểm tra.",
};

export default function Layout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="vi" className={`${text.variable} ${figures.variable}`}>
      <body><Nav />
        {recorded && <RecordedNotice />}
        {children}</body>
    </html>
  );
}
