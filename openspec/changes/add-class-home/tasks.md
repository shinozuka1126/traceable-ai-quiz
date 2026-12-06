## 1. 班级首页

- [x] 1.1 前端负责人核对班级和模块入口，通过严格规约校验。
- [x] 1.2 前端负责人实现欢迎页与角色卡片，验证构建和进入、返回、切班流程。
- [x] 1.3 前端负责人在 375/768/1440 px 验证不同身份、卡片数、横向溢出及减少动态效果。

2026-12-06，Windows，Vite 7.3.7。前端 tsc --noEmit 和 vite build 退出 0（44 modules transformed）。Playwright 在本机生产预览使用隔离的学生、教师会话与两个班级，分别验证欢迎语、四张入口、进入并返回、切班、列数、无横向溢出及减少动态效果。三种宽度与两种身份共 6 组 PASS，退出 0。未进行 Docker 部署或真实账号业务全流程验收。

## 2. 模块内页

- [x] 2.1 前端负责人调整模块标题、导航与内容布局，通过生产构建与不同宽度的角色导航回归。

2026-12-06：Windows，Vite 7.3.7。tsc --noEmit 与 vite build 退出 0（45 modules transformed）。Playwright 隔离数据验证 375/768/1440 px 教师、学生六次模块导航，检查知识库顺序、邀请码权限、返回及横向溢出，6 组 PASS。BASE_URL 指向 18084 运行 node scripts/focus-workbench-browser.mjs，三档 PASS，退出 0。此次未部署 Docker 或复跑真实后端业务全流程。
