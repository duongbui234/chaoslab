"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";

const labs = [["/", "Trả lời trễ"], ["/worker/", "Worker bị giết"], ["/lost-message/", "Đơn bị bỏ quên"]];

export default function Nav() {
  const path = usePathname();
  return (
    <nav aria-label="Các lab">
      {labs.map(([href, name], i) => (
        <Link key={href} href={href} aria-current={path === href ? "page" : undefined}>Lab {i + 1}: {name}</Link>
      ))}
    </nav>
  );
}
