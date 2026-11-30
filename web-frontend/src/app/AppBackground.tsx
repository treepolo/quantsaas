export function AppBackground() {
  return (
    <div
      aria-hidden
      className="pointer-events-none fixed inset-0 -z-10 bg-[#020617]"
      style={{
        backgroundImage:
          "radial-gradient(600px circle at 10% 8%, rgba(255, 140, 107, 0.09), transparent 65%), radial-gradient(700px circle at 92% 92%, rgba(14, 165, 233, 0.10), transparent 65%), radial-gradient(500px circle at 50% 35%, rgba(45, 212, 191, 0.06), transparent 65%)"
      }}
    />
  );
}
