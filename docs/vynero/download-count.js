(() => {
  const countNodes = document.querySelectorAll("[data-download-count]");
  if (!countNodes.length) return;
  const assetPattern = /^(Vynero|SpotVerse)-.*-windows-x64(?:-[A-Za-z0-9-]+)?\.(?:zip|exe)$/i;
  const show = value => {
    if (!Number.isSafeInteger(value) || value < 0) return;
    for (const node of countNodes) node.textContent = new Intl.NumberFormat("en-US").format(value);
  };
  const fetchJSON = async url => {
    const response = await fetch(url, {headers:{Accept:"application/json"},cache:"no-cache"});
    if (!response.ok) throw new Error("Download count unavailable");
    return response.json();
  };
  (async () => {
    try {
      let total = 0;
      for (let page=1; page<=100; page++) {
        const entries=await fetchJSON("https://api.github.com/repos/3mr-ops/Vynero/releases?per_page=100&page="+page);
        if (!Array.isArray(entries)) throw new Error("Unexpected release response");
        for (const release of entries) if (!release.draft) {
          for (const asset of release.assets || []) if (assetPattern.test(asset.name)) {
            if (!Number.isSafeInteger(asset.download_count) || asset.download_count < 0) throw new Error("Unexpected download count");
            total += asset.download_count;
          }
        }
        if (entries.length < 100) {show(total);return;}
      }
      throw new Error("Release pagination limit");
    } catch {
      try {
        const badge=await fetchJSON("https://raw.githubusercontent.com/3mr-ops/Vynero/vynero-pages/docs/vynero/download-count.json");
        if (/^\d+$/.test(badge.message)) show(Number(badge.message));
      } catch { /* retain the verified static count */ }
    }
  })();
})();