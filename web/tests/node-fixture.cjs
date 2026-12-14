// Standalone browser-only data. Previews may have no nodes or have real credentials.
module.exports = function nodeFixture(overrides) {
  return {
    id:'test', tag:'test', remark:'Test', protocol:'vless-reality', ipStack:'dual', listen:'::', port:443,
    enabled:true,activeClients:0,usedUpGB:0,usedDownGB:0,quotaPerCycleGB:0,speedLimitMbps:0,maxConcurrentIps:0,
    cyclePolicy:{enabled:false,intervalDays:30,resetTrafficOnCycle:true,maxCycles:0,currentCycle:1,nextResetAt:null},
    outboundTag:'direct',ruleIds:[],credentials:{},shareUri:'',...overrides,
  };
};
