import type { NextConfig } from "next";
import { PHASE_DEVELOPMENT_SERVER } from "next/constants";

// Bản build là file tĩnh, do server Go phục vụ cùng chỗ với API.
// Chỉ khi chạy "npm run dev" mới cần chuyển tiếp /api sang server Go trong Docker.
export default function config(phase: string): NextConfig {
  if (phase === PHASE_DEVELOPMENT_SERVER) {
    return {
      trailingSlash: true,
      rewrites: async () => [{ source: "/api/:path*", destination: "http://127.0.0.1:8080/api/:path*" }],
    };
  }
  return {
    output: "export",
    trailingSlash: true, // /worker/ thành worker/index.html
    basePath: process.env.NEXT_PUBLIC_BASE_PATH || undefined, // GitHub Pages đặt trang dưới /<tên repo>
  };
}
